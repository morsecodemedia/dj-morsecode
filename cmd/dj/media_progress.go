package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func openMediaProgress() (string, map[string]time.Duration, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "dj-morsecode", "media-progress.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return path, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var positions map[string]time.Duration
	if err = json.Unmarshal(data, &positions); err != nil {
		return "", nil, fmt.Errorf("read media progress: %w", err)
	}
	return path, positions, nil
}

func progressKey(item source.MediaItem) string {
	ref := item.Ref
	id := ref.ID
	if id == "" {
		id = ref.URI
	}
	origin := ref.Source.URI
	if ref.Source.Kind == source.KindLocal && ref.Source.ID != "" {
		origin = ""
	}
	data, _ := json.Marshal([4]string{string(ref.Source.Kind), ref.Source.ID, origin, id})
	return string(data)
}

func (m model) mediaPosition(item source.MediaItem) time.Duration {
	return m.MediaPositions[progressKey(item)]
}

func (m model) storeMediaPosition(item source.MediaItem, position time.Duration) model {
	if !item.Valid() || position == m.mediaPosition(item) {
		return m
	}
	positions := maps.Clone(m.MediaPositions)
	if positions == nil {
		positions = make(map[string]time.Duration)
	}
	if position == 0 {
		delete(positions, progressKey(item))
	} else {
		positions[progressKey(item)] = position
	}
	if m.MediaProgressPath != "" {
		if err := saveStateJSON(m.MediaProgressPath, positions); err != nil {
			m.PlaybackStatus = "Save media progress: " + err.Error()
			return m
		}
	}
	m.MediaPositions = positions
	return m
}

func (m model) checkpointMedia(snapshot playbackSnapshot, now time.Time, force bool) model {
	if !m.SourceMedia.Valid() || m.PlayingEntryID == 0 || snapshot.RootID != m.PlayingEntryID ||
		!snapshot.Valid || snapshot.Duration < 2*time.Minute || snapshot.IsIdle ||
		(!force && now.Sub(m.MediaProgressAt) < 10*time.Second) {
		return m
	}
	m.MediaProgressAt = now
	if snapshot.Position >= 15*time.Second && snapshot.Duration-snapshot.Position >= 5*time.Second {
		return m.storeMediaPosition(m.SourceMedia, snapshot.Position.Truncate(time.Second))
	}
	if snapshot.Position < 15*time.Second && m.MediaProgressStarted {
		return m.storeMediaPosition(m.SourceMedia, 0)
	}
	return m
}

func (m model) resumeMedia(item source.MediaItem) (model, bool) {
	offset := m.mediaPosition(item)
	if offset <= 0 {
		m.PlaybackStatus = "No saved position for this item."
		return m, false
	}
	next, started := m.loadSourceMedia(item)
	if started {
		next.PendingMediaOffset = offset
	}
	return next, started
}

func (m model) seekMedia(delta time.Duration) model {
	if !m.SourceMedia.Valid() || !m.LastPlayback.Valid || m.LastPlayback.RootID != m.PlayingEntryID || m.LastPlayback.Duration <= 0 || m.Player == nil {
		return m
	}
	m.PlaybackGeneration++
	if err := m.Player.Seek(delta, false); err != nil {
		m.PlaybackStatus = err.Error()
	}
	return m
}
