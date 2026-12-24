package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type audioLeveling [3]int

var audioLevelLabels = [3]string{"Live radio", "Music and other media", "Podcasts and audiobooks"}
var audioLevelStrengths = [3]string{"Off", "Gentle", "Strong"}

func audioLevelingPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "audio-leveling.json"), err
}

func loadAudioLeveling() (audioLeveling, error) {
	var settings audioLeveling
	path, err := audioLevelingPath()
	if err != nil {
		return settings, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return settings, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}
	if err == nil && slices.ContainsFunc(settings[:], func(level int) bool { return level < 0 || level >= len(audioLevelStrengths) }) {
		err = fmt.Errorf("invalid audio leveling profile")
	}
	if err != nil {
		return audioLeveling{}, err
	}
	return settings, nil
}

func (m model) applyAudioLeveling(item source.MediaItem, radio bool) model {
	if m.Player == nil {
		return m
	}
	group := 1
	if radio {
		group = 0
	} else if isSpokenWord(item) {
		group = 2
	}
	level := m.AudioLeveling[group]
	if level == m.AppliedAudioLevel {
		return m
	}
	if err := m.Player.SetAudioLeveling(level); err != nil {
		m.AudioLevelStatus = "Audio leveling unavailable. " + safeDiagnostic(err.Error())
		return m
	}
	m.AppliedAudioLevel = level
	m.AudioLevelStatus = ""
	return m
}

func (m model) updateAudioLeveling(key string) model {
	switch key {
	case "esc":
		m.AudioLevelOpen = false
	case "up", "k":
		m.AudioLevelIndex = max(0, m.AudioLevelIndex-1)
	case "down", "j":
		m.AudioLevelIndex = min(len(audioLevelLabels)-1, m.AudioLevelIndex+1)
	case "left", "right", "enter":
		level := m.AudioLeveling
		delta := 1
		if key == "left" {
			delta = -1
		}
		i := m.AudioLevelIndex
		level[i] = (level[i] + delta + len(audioLevelStrengths)) % len(audioLevelStrengths)
		path, err := audioLevelingPath()
		baseline := m.persistedProfile()
		if err == nil {
			err = saveReviewedPreference(path, loadAudioLeveling, baseline.Level, level)
		}
		if err != nil {
			m.AudioLevelStatus = err.Error()
			return m
		}
		baseline.Level = level
		m.setProfileBaseline(baseline)
		m.AudioLeveling = level
		if m.PendingStationID != "" || m.CurrentStationID != "" {
			return m.applyAudioLeveling(source.MediaItem{}, true)
		}
		item := m.SourceMedia
		if m.PendingMedia.Valid() {
			item = m.PendingMedia
		}
		if item.Valid() {
			return m.applyAudioLeveling(item, false)
		}
	}
	return m
}

func (m model) renderAudioLeveling() string {
	var rows []string
	for i, label := range audioLevelLabels {
		line := label + " · " + audioLevelStrengths[m.AudioLeveling[i]]
		if m.AudioLevelIndex == i {
			line = "▶ " + line
		}
		rows = append(rows, line)
	}
	if m.AudioLevelStatus != "" {
		rows = append(rows, m.AudioLevelStatus)
	}
	return ui.RenderWrappedControls("AUDIO LEVELING", rows, m.Width, "↑/↓ select source • ←/→ strength • esc back")
}
