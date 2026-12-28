package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const offlineJobSuffix = ".job.json"

type offlineJob struct {
	Item      source.MediaItem `json:"item"`
	Requested time.Time        `json:"requested"`
	RunAfter  time.Time        `json:"run_after,omitzero"`
	Attempts  int              `json:"attempts,omitempty"`
}

func rememberOfflineJob(path string, item source.MediaItem) error {
	jobPath := path + offlineJobSuffix
	job, err := readOptionalJSON[offlineJob](jobPath)
	if err != nil {
		return err
	}
	if job.Requested.IsZero() {
		job.Requested = time.Now().UTC()
	}
	job.Item = item
	return saveStateJSON(jobPath, job)
}

type offlineJobEntry struct {
	ID  string
	Job offlineJob
}

func readOfflineJobs() ([]offlineJobEntry, error) {
	dir, err := podcastDownloadDir()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []offlineJobEntry
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".audio"+offlineJobSuffix) {
			continue
		}
		id := strings.TrimSuffix(file.Name(), ".audio"+offlineJobSuffix)
		if _, err := offlineJobPath(id); err != nil {
			continue
		}
		job, err := readOfflineAuditFile[offlineJob](filepath.Join(dir, file.Name()), 64<<10)
		path, pathErr := podcastDownloadPath(job.Item)
		if err == nil && pathErr == nil && filepath.Base(path)+offlineJobSuffix == file.Name() {
			entries = append(entries, offlineJobEntry{ID: id, Job: job})
		}
	}
	return entries, nil
}

func listOfflineJobs(out io.Writer) error {
	entries, err := readOfflineJobs()
	if err != nil {
		return err
	}
	for _, entry := range entries {
		job := entry.Job
		state := "pending or interrupted"
		if _, size := localPodcastEpisode(job.Item); size > 0 {
			state = "download available"
		} else if !job.RunAfter.IsZero() {
			state = fmt.Sprintf("scheduled for %s · %d failed attempts", job.RunAfter.Local().Format(time.RFC3339), job.Attempts)
		}
		fmt.Fprintf(out, "%s · %q · %s\n", entry.ID, job.Item.Title, state)
	}
	return nil
}

func offlineJobPath(id string) (string, error) {
	if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" {
		return "", fmt.Errorf("use a job ID from dj offline-jobs")
	}
	dir, err := podcastDownloadDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, id+".audio"), nil
}

func resumeOfflineJob(ctx context.Context, id string) error {
	_, err := runOfflineJob(ctx, id, false, time.Now)
	return err
}

func runOfflineJob(ctx context.Context, id string, dueOnly bool, now func() time.Time) (bool, error) {
	path, err := offlineJobPath(id)
	if err != nil {
		return false, err
	}
	var item source.MediaItem
	attempted := false
	lock := withStateLock
	if dueOnly {
		lock = tryStateLock
	}
	err = lock(path+".download", func() error {
		job, err := readOfflineAuditFile[offlineJob](path+offlineJobSuffix, 64<<10)
		if dueOnly && os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if dueOnly && (job.RunAfter.IsZero() || job.RunAfter.After(now())) {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		actual, err := podcastDownloadPath(job.Item)
		if err != nil || actual != path {
			return fmt.Errorf("offline job does not match its episode")
		}
		item = job.Item
		attempted = true
		if _, size := localPodcastEpisode(item); size == 0 {
			if err := downloadPodcastFile(ctx, item, path, nil); err != nil {
				if !job.RunAfter.IsZero() && ctx.Err() != context.Canceled {
					job.Attempts = min(max(0, job.Attempts)+1, 10)
					delay := min(6*time.Hour, 5*time.Minute*time.Duration(1<<(job.Attempts-1)))
					job.RunAfter = now().Add(delay).UTC()
					err = errors.Join(err, saveStateJSON(path+offlineJobSuffix, job))
				}
				return err
			}
		}
		if err := os.Remove(path + offlineJobSuffix); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	})
	if attempted && err == nil {
		saveOfflineEpisodeMetadata(ctx, item)
	}
	return attempted, err
}

func scheduleOfflineEpisode(feedURL, id, when string, out io.Writer) error {
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return fmt.Errorf("provide a start time in RFC 3339 format: %w", err)
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return err
	}
	items := feeds[feedURL].Episodes
	index := slices.IndexFunc(items, func(item source.MediaItem) bool {
		return item.Ref.ID == id && item.Ref.Source.URI == feedURL
	})
	if index < 0 {
		return fmt.Errorf("episode is unavailable in the local feed cache; refresh the Podcast Inbox")
	}
	item := items[index]
	path, err := podcastDownloadPath(item)
	if err != nil {
		return err
	}
	return withStateLock(path+".download", func() error {
		if _, size := localPodcastEpisode(item); size > 0 {
			_, err := fmt.Fprintln(out, "Episode is already downloaded.")
			return err
		}
		job, err := readOptionalJSON[offlineJob](path + offlineJobSuffix)
		if err != nil {
			return err
		}
		if job.Requested.IsZero() {
			job.Requested = time.Now().UTC()
		}
		job.Item, job.RunAfter, job.Attempts = item, at.UTC(), 0
		if err := saveStateJSON(path+offlineJobSuffix, job); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Scheduled %q for %s.\n", item.Title, at.Format(time.RFC3339))
		return err
	})
}

func runScheduledOfflineJobs(args []string, out io.Writer) error {
	limit := 3
	if len(args) > 1 {
		return fmt.Errorf("use dj offline-run [LIMIT]")
	}
	if len(args) == 1 {
		var err error
		limit, err = strconv.Atoi(args[0])
		if err != nil || limit < 1 || limit > 10 {
			return fmt.Errorf("job limit must be 1–10")
		}
	}
	entries, err := readOfflineJobs()
	if err != nil {
		return err
	}
	now := time.Now()
	entries = slices.DeleteFunc(entries, func(entry offlineJobEntry) bool {
		return entry.Job.RunAfter.IsZero() || entry.Job.RunAfter.After(now)
	})
	slices.SortStableFunc(entries, func(a, b offlineJobEntry) int { return a.Job.RunAfter.Compare(b.Job.RunAfter) })
	if len(entries) == 0 {
		_, err = fmt.Fprintln(out, "No scheduled downloads are due.")
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	var failures error
	processed := 0
	for _, entry := range entries {
		if processed == limit || ctx.Err() != nil {
			break
		}
		attempted, err := runOfflineJob(ctx, entry.ID, true, time.Now)
		if attempted {
			processed++
		}
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("%s: %s", entry.ID, safeDiagnostic(err.Error())))
		} else if attempted {
			fmt.Fprintf(out, "Downloaded %q.\n", entry.Job.Item.Title)
		}
	}
	return errors.Join(failures, ctx.Err())
}

func discardOfflineJob(id string, in io.Reader, out io.Writer) error {
	path, err := offlineJobPath(id)
	if err != nil {
		return err
	}
	job, err := readOfflineAuditFile[offlineJob](path+offlineJobSuffix, 64<<10)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Discard the interrupted job and partial bytes for %q?\n", job.Item.Title)
	approved, err := confirmTransfer(in, out)
	if err != nil || !approved {
		return err
	}
	return withStateLock(path+".download", func() error {
		current, err := readOfflineAuditFile[offlineJob](path+offlineJobSuffix, 64<<10)
		if err != nil {
			return err
		}
		if !current.Requested.Equal(job.Requested) || !current.RunAfter.Equal(job.RunAfter) || current.Attempts != job.Attempts || progressKey(current.Item) != progressKey(job.Item) {
			return errStateChanged
		}
		return withFileLock(filepath.Join(filepath.Dir(path), ".budget-lock"), func() error {
			for _, suffix := range []string{".partial", ".partial.json", offlineJobSuffix} {
				if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
			return nil
		})
	})
}
