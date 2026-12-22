package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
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
	m.showTrackNote(fmt.Sprintf("Released on %s in %d.", release.Title, year), now)
}

func (m *model) showTrackNote(text string, now time.Time) {
	if m.EnrichmentStatus == metadata.MatchAccepted && m.canShowDJNote(now) && text != "" {
		m.DJNote = text
		m.DJNoteForTrack = true
		m.LastDJNote = now
	}
}

func (m model) clearTrackNote() model {
	if m.DJNoteForTrack {
		m.DJNote = ""
		m.DJNoteForTrack = false
	}
	return m
}

func (m model) appendDJNote(view string) string {
	if m.DJNote == "" {
		return view
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	lines := strings.SplitN(ansi.Wrap(ui.PlainLine(m.DJNote), width, ""), "\n", 3)
	if len(lines) > 2 {
		lines[1] = ansi.Truncate(lines[1]+"…", width, "…")
		lines = lines[:2]
	}
	for _, line := range lines {
		view = ui.AppendStatus(view, line, width)
	}
	return view
}
