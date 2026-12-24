package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type episodeStatus string

const (
	episodeUnplayed episodeStatus = "Unplayed"
	episodeStarted  episodeStatus = "In progress"
	episodeFinished episodeStatus = "Finished"
)

type episodeRecord struct {
	Item    source.MediaItem
	Status  episodeStatus
	Updated time.Time
}

func openEpisodeStatus() (string, map[string]episodeRecord, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "dj-morsecode", "episode-status.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return path, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var records map[string]episodeRecord
	if err = json.Unmarshal(data, &records); err != nil {
		return "", nil, fmt.Errorf("read episode status: %w", err)
	}
	return path, records, nil
}

func (m model) episodeState(item source.MediaItem) episodeStatus {
	if entry, ok := m.EpisodeRecords[progressKey(item)]; ok {
		return entry.Status
	}
	if m.mediaPosition(item) > 0 {
		return episodeStarted
	}
	return episodeUnplayed
}

func (m *model) setEpisodeStatus(item source.MediaItem, status episodeStatus) bool {
	if item.Ref.Source.Kind != source.KindPodcast {
		return false
	}
	return m.setEpisodeStatuses([]source.MediaItem{item}, status)
}

func (m *model) setEpisodeStatuses(items []source.MediaItem, status episodeStatus) bool {
	now := time.Now()
	apply := func(records map[string]episodeRecord) error {
		if records == nil {
			records = make(map[string]episodeRecord)
		}
		for _, item := range items {
			key := progressKey(item)
			before, latest := m.EpisodeRecords[key], records[key]
			if before.Status != latest.Status || !before.Updated.Equal(latest.Updated) {
				m.EpisodeRecords = records
				return errStateChanged
			}
		}
		for _, item := range items {
			records[progressKey(item)] = episodeRecord{Item: item, Status: status, Updated: now}
		}
		if m.EpisodeStatusPath != "" {
			if err := saveStateJSON(m.EpisodeStatusPath, records); err != nil {
				return err
			}
		}
		m.EpisodeRecords = records
		return nil
	}
	var err error
	if m.EpisodeStatusPath == "" {
		err = apply(maps.Clone(m.EpisodeRecords))
	} else {
		err = withStateLock(m.EpisodeStatusPath, func() error {
			records, err := readOptionalJSON[map[string]episodeRecord](m.EpisodeStatusPath)
			if err != nil {
				return err
			}
			return apply(records)
		})
	}
	if err != nil {
		m.PlaybackStatus = "Save episode status: " + err.Error()
	}
	return err == nil
}

func (m model) unfinishedEpisode() source.MediaItem {
	var selected episodeRecord
	for _, entry := range m.EpisodeRecords {
		if entry.Status == episodeStarted && m.mediaPosition(entry.Item) > 0 && entry.Updated.After(selected.Updated) {
			selected = entry
		}
	}
	if selected.Item.Valid() {
		return selected.Item
	}
	// Existing listening journals can have positions from before episode status was introduced.
	entries := m.listeningEntries()
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		if entry.Kind == history.KindMedia && entry.Media.Ref.Source.Kind == source.KindPodcast &&
			m.episodeState(entry.Media) == episodeStarted && m.mediaPosition(entry.Media) > 0 {
			return entry.Media
		}
	}
	return source.MediaItem{}
}
