package main

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) saveTrack(artist, title string) model {
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	if m.ObservationHistory == nil || artist == "" || title == "" {
		m.PlaybackStatus = "Saving a track requires a known artist, title, and local history."
		return m
	}
	if m.ObservationHistory.IsTrackSaved(artist, title) {
		m.PlaybackStatus = "Already saved: " + title
		return m
	}
	if err := m.ObservationHistory.SaveTrack(observation.SavedTrack{Artist: artist, Title: title, SavedAt: time.Now()}); err != nil {
		m.PlaybackStatus = err.Error()
	} else {
		m.PlaybackStatus = "Saved " + title + "."
	}
	return m
}

func (m model) savedTracks() []observation.SavedTrack {
	if m.ObservationHistory == nil {
		return nil
	}
	return m.ObservationHistory.SavedTracks()
}

func (m model) updateSavedTracks(key string) (tea.Model, tea.Cmd) {
	tracks := m.savedTracks()
	index := min(m.SavedTracksIndex, max(0, len(tracks)-1))
	switch key {
	case "esc":
		m.SavedTracksOpen = false
	case "up", "k":
		m.SavedTracksIndex = max(0, index-1)
	case "down", "j":
		m.SavedTracksIndex = min(index+1, max(0, len(tracks)-1))
	case "l", "d":
		if len(tracks) == 0 {
			break
		}
		track := tracks[index]
		if key == "l" {
			return m.openRelatedTracks(track.Artist, track.Title)
		}
		if err := m.ObservationHistory.RemoveSavedTrack(track); err != nil {
			m.PlaybackStatus = err.Error()
		} else {
			m.SavedTracksIndex = min(index, max(0, len(tracks)-2))
			m.PlaybackStatus = "Removed " + track.Title + "."
		}
	}
	return m, nil
}

func (m model) renderSavedTracks() string {
	tracks := m.savedTracks()
	selected := min(m.SavedTracksIndex, max(0, len(tracks)-1))
	count := m.infoListRows()
	start := min(max(0, selected-count/2), max(0, len(tracks)-count))
	var rows []string
	for i, track := range tracks[start:min(len(tracks), start+count)] {
		label := track.Artist + " — " + track.Title
		if start+i == selected {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	if len(rows) == 0 {
		rows = append(rows, "Save a track from Now Playing or its history details.")
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderInfoList("SAVED TRACKS", rows, m.Width, "↑/↓ select • l related tracks • d remove • esc back")
}
