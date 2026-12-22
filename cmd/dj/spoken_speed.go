package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

var spokenSpeeds = []float64{1, 1.25, 1.5, 1.75, 2}

func isSpokenWord(item source.MediaItem) bool {
	return item.Kind == source.MediaEpisode || item.Kind == source.MediaAudiobook
}

func openSpokenSpeed() (string, float64, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", 1, err
	}
	path := filepath.Join(dir, "dj-morsecode", "spoken-speed.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return path, 1, nil
	}
	if err != nil {
		return "", 1, err
	}
	var speed float64
	if json.Unmarshal(data, &speed) != nil || !slices.Contains(spokenSpeeds, speed) {
		return path, 1, fmt.Errorf("invalid spoken-word playback speed")
	}
	return path, speed, nil
}

func (m model) spokenSpeed() float64 {
	if m.SpokenSpeed > 0 {
		return m.SpokenSpeed
	}
	return 1
}

func (m model) applyMediaSpeed(item source.MediaItem) model {
	target := 1.0
	if isSpokenWord(item) {
		target = m.spokenSpeed()
	}
	current := m.AppliedSpeed
	if current == 0 {
		current = 1
	}
	if current == target || m.Player == nil {
		return m
	}
	if err := m.Player.SetSpeed(target); err != nil {
		m.PlaybackStatus = appendPlaybackStatus(m.PlaybackStatus, "Set playback speed: "+err.Error())
		return m
	}
	m.AppliedSpeed = target
	return m
}

func (m model) cycleSpokenSpeed() model {
	if !isSpokenWord(m.SourceMedia) {
		return m
	}
	index := slices.Index(spokenSpeeds, m.spokenSpeed())
	next := spokenSpeeds[(index+1)%len(spokenSpeeds)]
	old := m.SpokenSpeed
	m.SpokenSpeed = next
	m = m.applyMediaSpeed(m.SourceMedia)
	if m.AppliedSpeed != next {
		m.SpokenSpeed = old
		return m
	}
	if m.SpokenSpeedPath != "" {
		if err := saveStateJSON(m.SpokenSpeedPath, next); err != nil {
			m.PlaybackStatus = "Save playback speed: " + err.Error()
			return m
		}
	}
	m.PlaybackStatus = fmt.Sprintf("Playback speed %g×.", next)
	return m
}
