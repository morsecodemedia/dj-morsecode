package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const offlineShowPolicyFile = "offline-show-limits.json"

func manageOfflineShowLimit(args []string, out io.Writer) error {
	if len(args) != 1 && len(args) != 2 {
		return fmt.Errorf("use offline-show-limit FEED_URL [MIB]")
	}
	path, err := appConfigPath(offlineShowPolicyFile)
	if err != nil {
		return err
	}
	if len(args) == 1 {
		limit, err := offlineShowLimit(args[0])
		if err == nil {
			fmt.Fprintf(out, "Show limit: %d MiB (0 uses the global limit).\n", limit>>20)
		}
		return err
	}
	mib, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || mib < 0 || mib > 1_048_576 {
		return fmt.Errorf("choose a limit from 0 to 1048576 MiB")
	}
	if _, err := cachedFeedEpisodes(args[0]); err != nil {
		return err
	}
	return withStateLock(path, func() error {
		limits, err := readOptionalJSON[map[string]int64](path)
		if err != nil {
			return err
		}
		if limits == nil {
			limits = make(map[string]int64)
		}
		if mib == 0 {
			delete(limits, args[0])
		} else {
			limits[args[0]] = mib << 20
		}
		return saveStateJSON(path, limits)
	})
}

func offlineShowLimit(feed string) (int64, error) {
	path, err := appConfigPath(offlineShowPolicyFile)
	if err != nil {
		return 0, err
	}
	limits, err := readOptionalJSON[map[string]int64](path)
	return limits[feed], err
}

type offlineShowSpace struct {
	Used, Reserved int64
}

func inspectShowSpace(dir, feed, exclude string, reserve bool) (offlineShowSpace, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return offlineShowSpace{}, nil
	}
	if err != nil {
		return offlineShowSpace{}, err
	}
	items := make(map[string]offlineJob)
	for _, entry := range files {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".audio.json") {
			item, err := readOfflineAuditFile[source.MediaItem](filepath.Join(dir, name), 64<<10)
			if p, e := podcastDownloadPath(item); err == nil && e == nil && filepath.Base(p)+".json" == name {
				items[p] = offlineJob{Item: item}
			}
		}
	}
	jobs, err := readOfflineJobs()
	if err != nil {
		return offlineShowSpace{}, err
	}
	for _, job := range jobs {
		if path, err := podcastDownloadPath(job.Job.Item); err == nil {
			items[path] = job.Job
		}
	}
	var space offlineShowSpace
	for path, job := range items {
		if path == exclude || job.Item.Ref.Source.URI != feed {
			continue
		}
		regularSize := func(suffix string) int64 {
			if info, err := os.Lstat(path + suffix); err == nil && info.Mode().IsRegular() {
				return info.Size()
			}
			return 0
		}
		audio, partial := regularSize(""), regularSize(".partial")
		space.Used += audio + partial + regularSize(".publisher.json")
		if reserve && audio == 0 && job.Review == "" && !job.RunAfter.IsZero() {
			space.Reserved += max(0, min(episodeDownloadLimit, job.Item.EnclosureBytes)-partial)
		}
	}
	return space, nil
}

func queuedOfflineReservations(jobs []offlineJobEntry) map[string]int64 {
	reservations := make(map[string]int64)
	for _, entry := range jobs {
		job := entry.Job
		if job.Review != "" || job.RunAfter.IsZero() {
			continue
		}
		if _, size := localPodcastEpisode(job.Item); size != 0 {
			continue
		}
		path, err := podcastDownloadPath(job.Item)
		if err != nil {
			continue
		}
		var partial int64
		if info, err := os.Lstat(path + ".partial"); err == nil && info.Mode().IsRegular() {
			partial = info.Size()
		}
		reservations[progressKey(job.Item)] = max(0, min(episodeDownloadLimit, job.Item.EnclosureBytes)-partial)
	}
	return reservations
}

func offlineAdditionalBytes(item source.MediaItem) int64 {
	path, err := podcastDownloadPath(item)
	if err == nil {
		if info, err := os.Lstat(path + ".partial"); err == nil && info.Mode().IsRegular() {
			return max(0, item.EnclosureBytes-info.Size())
		}
	}
	return max(0, item.EnclosureBytes)
}

func previewOfflinePackSpace(pack approvedOfflinePack, out io.Writer) error {
	dir, err := podcastDownloadDir()
	if err != nil {
		return err
	}
	limit, err := offlineShowLimit(pack.Feed)
	if err != nil {
		return err
	}
	space, err := inspectShowSpace(dir, pack.Feed, "", true)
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
	reservations := queuedOfflineReservations(jobs)
	global := max(0, podcastBudget()-used)
	for _, size := range reservations {
		global = max(0, global-size)
	}
	show := int64(1 << 62)
	if limit > 0 {
		show = max(0, limit-space.Used-space.Reserved)
	}
	fmt.Fprintf(out, "Show uses %d bytes including partials and protected episodes, with %d bytes reserved for scheduled work.\n", space.Used, space.Reserved)
	fmt.Fprintf(out, "Show limit %d bytes (0 uses global) · %d global bytes available after scheduled reservations.\n", limit, global)
	for _, item := range pack.Episodes {
		status := "fits"
		size := offlineAdditionalBytes(item)
		_, scheduled := reservations[progressKey(item)]
		switch {
		case localEpisodePresent(item):
			status = "downloaded"
		case scheduled:
			status = "already scheduled"
		case item.EnclosureBytes <= 0:
			status = "size unknown"
		case item.EnclosureBytes > episodeDownloadLimit || size > min(global, show):
			status = "exceeds available space"
		default:
			global -= size
			show -= size
		}
		fmt.Fprintf(out, "  %q · %s · %d estimated additional bytes\n", item.Title, status, size)
	}
	return nil
}

func localEpisodePresent(item source.MediaItem) bool {
	_, size := localPodcastEpisode(item)
	return size > 0
}

func runFirstOfflinePack(in io.Reader, out io.Writer, now time.Time) error {
	path, err := appConfigPath("staged-offline-packs.json")
	if err != nil {
		return err
	}
	packs, err := readOptionalJSON[[]stagedOfflinePack](path)
	if err != nil {
		return err
	}
	for _, entry := range packs {
		if !entry.Paused {
			return manageStagedOfflinePacks([]string{"run", entry.Name}, in, out, now)
		}
	}
	return fmt.Errorf("no active staged pack")
}
