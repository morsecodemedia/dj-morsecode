package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

const (
	djNoteDuration = 8 * time.Second
	djNoteCooldown = 30 * time.Minute
)

func (m *model) noteStationReturn(stationID string, now time.Time) {
	if m.ObservationHistory == nil || !m.canShowDJNote(now) {
		return
	}
	outcomes := m.ObservationHistory.StationOutcomes()
	for i := len(outcomes) - 1; i >= 0; i-- {
		event := outcomes[i]
		if event.StationID != stationID || event.Kind != observation.StationTuneConfirmed {
			continue
		}
		days := int(now.Sub(event.ObservedAt) / (24 * time.Hour))
		if days >= 7 {
			m.DJNote = fmt.Sprintf("Last heard this station %d days ago.", days)
			m.LastDJNote = now
		}
		return
	}
}

func (m model) canShowDJNote(now time.Time) bool {
	return m.LastDJNote.IsZero() || now.Sub(m.LastDJNote) >= djNoteCooldown
}

func (m *model) noteTrackRelease(release metadata.ReleaseContext, now time.Time) {
	if !m.canShowDJNote(now) || m.EnrichmentStatus != metadata.MatchAccepted ||
		release.Provider == "" || release.Title == "" || len(release.Date) < 4 {
		return
	}
	year, err := strconv.Atoi(release.Date[:4])
	if err != nil || year <= 0 || year > now.Year() {
		return
	}
	m.DJNote = fmt.Sprintf("Released on %s in %d.", release.Title, year)
	m.DJNoteForTrack = true
	m.LastDJNote = now
}

func (m model) clearReleaseNote() model {
	if m.DJNoteForTrack {
		m.DJNote = ""
		m.DJNoteForTrack = false
	}
	return m
}
