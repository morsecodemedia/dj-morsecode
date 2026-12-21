package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) listeningEntries() []history.Entry {
	if m.ObservationHistory == nil {
		return nil
	}
	return history.Derive(m.ObservationHistory.ListeningObservations())
}

func (m model) infoListRows() int {
	height := m.Height
	if height == 0 {
		height = 24
	}
	// Leave room for the title, dividers, status and controls.
	return max(1, height-8)
}

func (m model) maxListeningHistoryOffset() int {
	return max(0, len(m.listeningEntries())-m.infoListRows())
}

func (m model) renderListeningHistory() string {
	entries := m.listeningEntries()
	rows := m.infoListRows()
	offset := min(m.ListeningHistoryOffset, max(0, len(entries)-rows))
	end := len(entries) - offset
	start := max(0, end-rows)

	status := ""
	if m.ObservationHistory != nil && m.ObservationHistory.Err() != nil {
		status = "History storage error: " + m.ObservationHistory.Err().Error()
	}
	return ui.RenderListeningHistory(entries[start:end], m.Width, status)
}
