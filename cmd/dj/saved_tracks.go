package main

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) saveTrack(artist, title string, item source.MediaItem) model {
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	if item.Valid() && title == "" {
		title = item.Ref.Name
	}
	if m.ObservationHistory == nil || title == "" || (artist == "" && !item.Valid()) {
		m.PlaybackStatus = "Saving a track requires a known artist, title, and local history."
		return m
	}
	if !item.Valid() && m.ObservationHistory.IsTrackSaved(artist, title) {
		m.PlaybackStatus = "Already saved: " + title
		return m
	}
	track, found := m.ObservationHistory.SavedTrack(artist, title)
	if !found {
		track = observation.SavedTrack{Artist: artist, Title: title, SavedAt: time.Now()}
	}
	if !track.Media.Valid() {
		track.Media = item
	}
	if err := m.ObservationHistory.SaveTrack(track); err != nil {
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
	if key == "L" && len(tracks) > 0 {
		return m.findLocalRelink(tracks[index].Media)
	}

	switch key {
	case "u":
		return m.undoSavedTrack(), nil
	case "esc":
		m.SavedTracksOpen = false
	case "up", "k":
		m.SavedTracksIndex = max(0, index-1)
	case "down", "j":
		m.SavedTracksIndex = min(index+1, max(0, len(tracks)-1))
	case "l", "d", "enter", "a", "f", "F", "w":
		if len(tracks) == 0 {
			break
		}
		track := tracks[index]
		switch key {
		case "w":
			return m.openTrackBrowserSearch(track.Artist, track.Title), nil
		case "f":
			return m.findSavedMedia(track)
		case "F":
			return m.openSavedCopies(track), nil
		case "l":
			return m.openRelatedTracks(track.Artist, track.Title)
		case "enter", "a":
			if !track.Media.Valid() {
				m.PlaybackStatus = "No playable source saved for this track."
				break
			}
			if _, err := m.mediaPlaybackAddress(track.Media); err != nil && len(track.Alternates) > 0 {
				next := m.openSavedCopies(track)
				next.LibraryPicker.Status = "Primary copy unavailable. Choose an alternate."
				return next, nil
			}
			if key == "a" {
				return m.enqueueMedia(track.Media), nil
			}
			next, started := m.loadSourceMedia(track.Media)
			if started {
				next.SavedTracksOpen = false
				if len(track.Alternates) > 0 {
					next.SavedTrackPlayback = &track
				}
			} else if len(track.Alternates) > 0 {
				return next.offerSavedAlternates(&track), nil
			}
			return next, nil
		}
		if key != "d" {
			break
		}
		if err := m.ObservationHistory.RemoveSavedTrack(track); err != nil {
			m.PlaybackStatus = err.Error()
		} else {
			m.SavedTracksIndex = min(index, max(0, len(tracks)-2))
			m.TrackUndo = savedTrackUndo{track, time.Now().Add(undoWindow)}
			m.PlaybackStatus = "Removed " + track.Title + ". Press u to undo."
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
		label := track.Title
		if track.Artist != "" {
			label = track.Artist + " — " + label
		}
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
	footer := "↑/↓ select • f find playable • F saved copies • l related • w music search • d remove • esc back"
	if len(tracks) > 0 && tracks[selected].Media.Valid() {
		footer = "enter play • a queue • " + footer
	}
	return ui.RenderWrappedControls("SAVED TRACKS", rows, m.Width, footer)
}

func (m model) offerSavedAlternates(track *observation.SavedTrack) model {
	return m.offerSavedAlternatesAt(track, 0)
}

func (m model) offerSavedAlternatesAt(track *observation.SavedTrack, offset time.Duration) model {
	if track == nil {
		return m
	}
	m = m.openSavedCopies(*track)
	if len(m.LibraryPicker.Items) > 1 {
		m.LibraryPicker.Index = 1
	}
	m.LibraryPicker.Status = "Primary copy unavailable. Choose an alternate."
	m.LibraryPicker.AlternateCheckpoint = offset
	return m
}
