package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type recapNote struct {
	Artist, Title string
	Note          metadata.TrackNote
}

func (m model) openDiscoveryRecap(now time.Time) model {
	m = m.leaveCommandMode()
	window := now.AddDate(0, 0, -7)
	v := discoveryView{Open: true, Recap: true, Request: m.Discovery.Request + 1}
	v.Status = "Discoveries and saves from the last seven days."
	seen := make(map[string]bool)
	found := 0
	for _, entry := range m.listeningEntries() {
		if entry.Kind != history.KindStation || seen[entry.StationID] {
			continue
		}
		seen[entry.StationID] = true
		if entry.PlayedAt.Before(window) || entry.PlayedAt.After(now) {
			continue
		}
		station, ok := radio.Find(entry.StationID)
		if ok && !m.HiddenStations.Contains(station.ID) {
			v.Rows = append(v.Rows, discoveryRow{Group: "New station", Label: station.Name, Station: station.ID})
			found++
			if found == 12 {
				break
			}
		}
	}
	for index, track := range m.savedTracks() {
		if index >= 12 || track.SavedAt.Before(window) || track.SavedAt.After(now) {
			break
		}
		v.Rows = append(v.Rows, discoveryRow{Group: "Saved", Label: track.Artist + " — " + track.Title, Media: track.Media, Bookmark: &track})
	}
	if m.ObservationHistory != nil {
		listens := m.ObservationHistory.RadioListens()
		seenNotes := make(map[string]bool)
		for i := len(listens) - 1; i >= 0 && len(seenNotes) < 12; i-- {
			listen := listens[i]
			if listen.PlayedAt.Before(window) || listen.PlayedAt.After(now) || seenNotes[listen.RecordingID] {
				continue
			}
			if note, ok := djStories[listen.RecordingID]; ok {
				seenNotes[listen.RecordingID] = true
				v.Rows = append(v.Rows, discoveryRow{Group: "DJ Note", Label: listen.Artist + " — " + listen.Title, Note: &recapNote{listen.Artist, listen.Title, note}})
			}
		}
	}
	m.Discovery = v
	return m
}
