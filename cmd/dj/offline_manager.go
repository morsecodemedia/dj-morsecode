package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type downloadProgress struct {
	Written, Expected atomic.Int64
}

func (p *downloadProgress) Write(data []byte) (int, error) {
	p.Written.Add(int64(len(data)))
	return len(data), nil
}

func podcastBudget() int64 {
	mib, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("DJ_MORSECODE_OFFLINE_BUDGET_MIB")), 10, 64)
	if err != nil || mib < 1 || mib > 1_048_576 {
		return 4 << 30
	}
	return mib << 20
}

func offlineDiskUsage(dir string) (int64, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var total int64
	for _, file := range files {
		if !file.Type().IsRegular() || !(strings.HasSuffix(file.Name(), ".audio") || strings.HasSuffix(file.Name(), ".audio.publisher.json")) {
			continue
		}
		info, err := file.Info()
		if err != nil {
			return 0, err
		}
		total += info.Size()
	}
	return total, nil
}

func installEpisodeDownload(temp, path string, size int64, item source.MediaItem) error {
	dir := filepath.Dir(path)
	return withFileLock(filepath.Join(dir, ".budget-lock"), func() error {
		if _, existing := localPodcastEpisode(item); existing > 0 {
			return nil
		}
		usage, err := offlineDiskUsage(dir)
		if err != nil {
			return err
		}
		if usage+size > podcastBudget() {
			return fmt.Errorf("offline storage budget reached; review downloads to free space")
		}
		if err := saveStateJSON(path+".json", item); err != nil {
			return err
		}
		if err := os.Link(temp, path); err != nil {
			_ = os.Remove(path + ".json")
			return err
		}
		return nil
	})
}

func deleteOfflineEpisode(path string, preserveProtected bool) error {
	return withFileLock(filepath.Join(filepath.Dir(path), ".budget-lock"), func() error {
		if preserveProtected {
			if _, err := os.Lstat(path + ".keep"); !os.IsNotExist(err) {
				return fmt.Errorf("download is protected or could not be checked")
			}
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		_ = os.Remove(path + ".json")
		_ = os.Remove(path + ".publisher.json")
		_ = os.Remove(path + ".keep")
		return nil
	})
}

func episodeProtected(item source.MediaItem) bool {
	path, err := podcastDownloadPath(item)
	if err != nil {
		return false
	}
	_, err = os.Lstat(path + ".keep")
	return err == nil
}

func (m model) toggleEpisodeProtection(item source.MediaItem) model {
	path, size := localPodcastEpisode(item)
	if size == 0 {
		return m
	}
	var err error
	if episodeProtected(item) {
		err = os.Remove(path + ".keep")
	} else {
		err = writeStateJSON(path+".keep", true, false)
	}
	m.Podcasts.Status = "Download protection updated."
	if err != nil {
		m.Podcasts.Status = err.Error()
	}
	return m
}

func (m model) reviewOfflineCleanup() model {
	v := &m.Podcasts
	v.Cleanup = nil
	for _, item := range v.OfflineItems {
		if m.episodeState(item) == episodeFinished && !episodeProtected(item) && progressKey(item) != progressKey(m.SourceMedia) && progressKey(item) != progressKey(m.PendingMedia) {
			v.Cleanup = append(v.Cleanup, item)
		}
	}
	v.CleanupIndex = 0
	if len(v.Cleanup) == 0 {
		v.Status = "No finished, unprotected downloads to clean up."
	}
	return m
}

func (m model) updateOfflineCleanup(key string) model {
	v := &m.Podcasts
	switch key {
	case "up", "k":
		v.CleanupIndex = max(0, v.CleanupIndex-1)
	case "down", "j":
		v.CleanupIndex = min(len(v.Cleanup)-1, v.CleanupIndex+1)
	case "esc":
		v.Cleanup = nil
	case "y":
		deleted := 0
		for _, item := range v.Cleanup {
			if episodeProtected(item) || m.episodeState(item) != episodeFinished {
				continue
			}
			path, _ := localPodcastEpisode(item)
			if path == "" {
				continue
			}
			if err := deleteOfflineEpisode(path, true); err == nil {
				deleted++
			}
		}
		v.OfflineItems, _ = downloadedEpisodes()
		v.Status = fmt.Sprintf("Removed %d finished downloads.", deleted)
		v.Cleanup = nil
	}
	return m
}

func (m model) renderOfflineCleanup() string {
	v := m.Podcasts
	const footer = "↑/↓ scroll • y delete listed downloads • esc cancel"
	var usage int64
	for _, item := range v.Cleanup {
		_, n := localPodcastEpisode(item)
		usage += n
	}
	rows := []string{fmt.Sprintf("%d finished episodes · %.1f MiB", len(v.Cleanup), float64(usage)/(1<<20))}
	rows = append(rows, mediaRows(v.Cleanup, v.CleanupIndex, m.visibleListRows(footer, 1), false)...)
	return ui.RenderWrappedControls("REVIEW OFFLINE CLEANUP", rows, m.Width, footer)
}
