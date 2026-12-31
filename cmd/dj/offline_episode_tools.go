package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func planOfflinePack(args []string, in io.Reader, out io.Writer, now time.Time) error {
	return planOrStageOfflinePack("", args, in, out, now)
}

func planOrStageOfflinePack(name string, args []string, in io.Reader, out io.Writer, now time.Time) error {
	if len(args) < 2 || len(args) > 21 {
		return fmt.Errorf("use dj offline-pack FEED_URL EPISODE_ID... (up to 20)")
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return err
	}
	feed := feeds[args[0]]
	dir, err := podcastDownloadDir()
	if err != nil {
		return err
	}
	used, err := offlineDiskUsage(dir)
	if err != nil {
		return err
	}
	available := max(0, podcastBudget()-used)
	var actions []source.MediaItem
	seen := make(map[string]bool)
	var total int64
	for _, id := range args[1:] {
		if seen[id] {
			continue
		}
		seen[id] = true
		i := slices.IndexFunc(feed.Episodes, func(item source.MediaItem) bool { return item.Ref.ID == id && item.Ref.Source.URI == args[0] })
		if i < 0 {
			return fmt.Errorf("episode %q is missing from the selected cached feed", id)
		}
		item := feed.Episodes[i]
		if _, size := localPodcastEpisode(item); size > 0 {
			fmt.Fprintf(out, "%q · already available\n", item.Title)
			continue
		}
		switch {
		case item.EnclosureBytes <= 0:
			fmt.Fprintf(out, "%q · unknown size · review individually\n", item.Title)
		case item.EnclosureBytes > episodeDownloadLimit || item.EnclosureBytes > available-total:
			fmt.Fprintf(out, "%q · %d estimated bytes · exceeds remaining budget\n", item.Title, item.EnclosureBytes)
		default:
			total += item.EnclosureBytes
			actions = append(actions, item)
			fmt.Fprintf(out, "%q · %d estimated bytes · would schedule\n", item.Title, item.EnclosureBytes)
		}
	}
	fmt.Fprintf(out, "%d estimated bytes of %d available · %d jobs\n", total, available, len(actions))
	if len(actions) == 0 || in == nil {
		return nil
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	used, err = offlineDiskUsage(dir)
	if err != nil {
		return err
	}
	if total > podcastBudget()-used {
		return errStateChanged
	}
	if name != "" {
		return addStagedOfflinePack(name, approvedOfflinePack{Feed: args[0], Episodes: actions})
	}
	path, err := appConfigPath("approved-offline-pack.json")
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[approvedOfflinePack](path)
		if err != nil {
			return err
		}
		if len(current.Episodes) > 0 {
			return fmt.Errorf("finish the previously approved offline pack first")
		}
		pack := approvedOfflinePack{Feed: args[0], Episodes: actions}
		if err := saveStateJSON(path, pack); err != nil {
			return err
		}
		return scheduleApprovedOfflinePack(path, pack, out, now)
	})

}

func repairOfflineEpisode(id, action string, in io.Reader, out io.Writer) error {
	path, err := offlineJobPath(id)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	audit, err := scanOfflineDownloads(dir)
	if err != nil {
		return err
	}
	for _, entry := range audit.Episodes {
		if entry.ID == id {
			fmt.Fprintf(out, "Episode %s · protected %t · %d audio bytes\n", id, entry.Protected, entry.AudioBytes)
			for _, issue := range entry.Issues {
				fmt.Fprintln(out, issue)
			}
		}
	}
	if action == "" {
		return nil
	}
	if action == "verify" {
		return withFileLock(filepath.Join(dir, ".budget-lock"), func() error {
			before, err := readOptionalJSON[offlineIntegrity](path + offlineIntegritySuffix)
			if err != nil {
				return err
			}
			current, err := inspectOfflineFile(path)
			if err != nil {
				return err
			}
			if before == (offlineIntegrity{}) {
				return fmt.Errorf("download has no recorded checksum")
			}
			if current != before {
				return fmt.Errorf("checksum or size mismatch")
			}
			_, err = fmt.Fprintln(out, "Offline audio checksum verified.")
			return err
		})
	}
	if action != "metadata" && action != "redownload" {
		return fmt.Errorf("choose verify, metadata, or redownload")
	}
	item, err := readOfflineAuditFile[source.MediaItem](path+".json", 64<<10)
	if err != nil {
		_, feeds, cacheErr := openEpisodeCache()
		if cacheErr != nil {
			return cacheErr
		}
		for _, feed := range feeds {
			i := slices.IndexFunc(feed.Episodes, func(candidate source.MediaItem) bool {
				p, e := podcastDownloadPath(candidate)
				return e == nil && p == path
			})
			if i >= 0 {
				item = feed.Episodes[i]
				break
			}
		}
	}
	if expected, err := podcastDownloadPath(item); err != nil || expected != path {
		return fmt.Errorf("no manifest or cached feed episode matches this download ID")
	}
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if info != nil && !info.Mode().IsRegular() {
		return fmt.Errorf("invalid audio file")
	}

	fmt.Fprintf(out, "Apply %s for %q?\n", action, item.Title)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if action == "redownload" {
		return withStateLock(path+".download", func() error {
			if err := downloadPodcastFile(ctx, item, path, nil, info); err != nil {
				return err
			}
			if err := saveStateJSON(path+".json", item); err != nil {
				return err
			}
			_, err := fmt.Fprintln(out, "Offline audio replaced.")
			return err
		})
	}
	prior := readOfflineEpisodeMetadata(item)
	next := prior
	if item.TranscriptURL != "" {
		next.Transcript, next.TranscriptVersion, err = podcast.ReadTranscriptVersion(ctx, item, 0)
		if err != nil {
			return fmt.Errorf("refresh transcript: %s", safeDiagnostic(err.Error()))
		}
	}
	if item.ChaptersURL != "" {
		next.Chapters, err = podcast.ReadChapters(ctx, item.ChaptersURL, item.Ref.Source.URI)
		if err != nil {
			return fmt.Errorf("refresh chapters: %s", safeDiagnostic(err.Error()))
		}
	}
	if strings.TrimSpace(item.TranscriptURL+item.ChaptersURL) == "" {
		return fmt.Errorf("episode has no publisher metadata links")
	}
	return withFileLock(filepath.Join(dir, ".budget-lock"), func() error {
		latest, err := os.Lstat(path)
		if err != nil || info == nil || !os.SameFile(info, latest) {
			return errStateChanged
		}
		if !reflect.DeepEqual(readOfflineEpisodeMetadata(item), prior) {
			return errStateChanged
		}
		if err := writeOfflineEpisodeMetadata(path, next); err != nil {
			return err
		}
		return saveStateJSON(path+".json", item)
	})
}

type approvedOfflinePack struct {
	Name     string `json:",omitempty"`
	Feed     string
	Episodes []source.MediaItem
}

func resumeOfflinePack(apply bool, out io.Writer, now time.Time) error {
	path, err := appConfigPath("approved-offline-pack.json")
	if err != nil {
		return err
	}
	if apply {
		return withStateLock(path, func() error {
			pack, err := readOptionalJSON[approvedOfflinePack](path)
			if err != nil {
				return err
			}
			return scheduleApprovedOfflinePack(path, pack, out, now)
		})
	}
	pack, err := readOptionalJSON[approvedOfflinePack](path)
	if err != nil {
		return err
	}
	if pack.Name != "" {
		fmt.Fprintf(out, "Approved pack %q\n", pack.Name)
	}
	for _, item := range pack.Episodes {
		fmt.Fprintf(out, "%q · %d estimated bytes remaining\n", item.Title, item.EnclosureBytes)
	}
	_, err = fmt.Fprintf(out, "%d episodes awaiting scheduling\n", len(pack.Episodes))
	return err
}

func scheduleApprovedOfflinePack(path string, pack approvedOfflinePack, out io.Writer, now time.Time) error {
	dir, err := podcastDownloadDir()
	if err != nil {
		return err
	}
	used, err := offlineDiskUsage(dir)
	if err != nil {
		return err
	}
	jobs, err := readOfflineJobs()
	if err != nil {
		return err
	}
	var reserved int64
	for _, size := range queuedOfflineReservations(jobs) {
		reserved += size
	}
	available := max(0, podcastBudget()-used-reserved)
	limit, err := offlineShowLimit(pack.Feed)
	if err != nil {
		return err
	}
	showAvailable := int64(1 << 62)
	if limit > 0 {
		space, err := inspectShowSpace(dir, pack.Feed, "", true)
		if err != nil {
			return err
		}
		showAvailable = max(0, limit-space.Used-space.Reserved)
	}
	for len(pack.Episodes) > 0 {
		item := pack.Episodes[0]
		_, size := localPodcastEpisode(item)
		scheduled := slices.ContainsFunc(jobs, func(job offlineJobEntry) bool {
			return progressKey(job.Job.Item) == progressKey(item) && !job.Job.RunAfter.IsZero()
		})
		if size <= 0 && !scheduled {
			additional := offlineAdditionalBytes(item)
			if item.EnclosureBytes <= 0 || item.EnclosureBytes > episodeDownloadLimit || additional > min(available, showAvailable) {
				return fmt.Errorf("insufficient space remains; the pack is saved for resume")
			}
			if err := scheduleOfflineEpisode(pack.Feed, item.Ref.ID, now.Format(time.RFC3339), out); err != nil {
				return err
			}
			available -= additional
			showAvailable -= additional
		}
		pack.Episodes = pack.Episodes[1:]
		if err := saveStateJSON(path, pack); err != nil {
			return err
		}
	}
	return nil
}
