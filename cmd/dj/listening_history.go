package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

var historyFilters = [...]struct {
	kind  history.Kind
	label string
}{
	{"", "All"},
	{history.KindStation, "Stations"},
	{history.KindTrack, "Radio tracks"},
	{history.KindMedia, "Media"},
}

type listeningProjection struct {
	Revision uint64
	Ready    bool
	Entries  []history.Entry
}

func (m model) listeningEntries() []history.Entry {
	if m.ObservationHistory == nil {
		return nil
	}
	projection := m.ListeningProjection
	if projection == nil {
		return history.Derive(m.ObservationHistory.ListeningObservations())
	}
	if !projection.Ready || projection.Revision != m.ObservationHistory.HistoryRevision {
		projection.Entries = history.Derive(m.ObservationHistory.ListeningObservations())
		projection.Revision = m.ObservationHistory.HistoryRevision
		projection.Ready = true
	}
	return projection.Entries
}

func (m model) filteredListeningEntries() []history.Entry {
	entries := m.listeningEntries()
	kind := historyFilters[m.ListeningHistoryFilter].kind
	if kind == "" && len(m.HistorySearch.Words) == 0 && m.HistorySearch.From.IsZero() && m.HistorySearch.Until.IsZero() {
		return entries
	}
	var filtered []history.Entry
	for _, entry := range entries {
		if (kind == "" || kind == entry.Kind) && m.HistorySearch.matches(entry) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func (m model) infoListRows() int {
	height := m.Height
	if height <= 0 {
		height = 24
	}
	return max(1, height-8)
}

func (m model) visibleListRows(footer string, reserved int) int {
	height := m.Height
	if height <= 0 {
		height = 24
	}
	return max(1, height-2-len(ui.ControlLines(footer, m.Width))-reserved)
}

func (m model) maxListeningHistoryOffset() int {
	return max(0, len(m.filteredListeningEntries())-1)
}

func (m model) renderListeningHistory() string {
	if m.HistoryPrivacy.Open {
		return m.renderHistoryPrivacy()
	}
	if m.HistoryExport.Open {
		return m.renderHistoryExport()
	}
	entries := m.filteredListeningEntries()
	const footer = "/ search • enter details • tab filter • x export • p privacy • esc back"
	status := ""
	if m.ObservationHistory != nil && m.ObservationHistory.Err() != nil {
		status = "History storage error: " + m.ObservationHistory.Err().Error()
	}
	reserved := 1
	if m.HistorySearch.Query != "" {
		reserved++
	}
	if status != "" {
		reserved++
	}
	rows := m.visibleListRows(footer, reserved)
	showDates := rows > 1
	end := len(entries) - min(m.ListeningHistoryOffset, max(0, len(entries)-1))
	start, used := end, 0
	for start > 0 {
		date := entries[start-1].PlayedAt.Local().Format("2006-01-02")
		extra := 1
		if showDates && (start == end || date != entries[start].PlayedAt.Local().Format("2006-01-02")) {
			extra++
		}
		if used+extra > rows {
			break
		}
		start--
		used += extra
	}

	lines := []string{"Filter  " + historyFilters[m.ListeningHistoryFilter].label}
	if m.HistorySearch.Query != "" {
		lines = append(lines, "Search  "+m.HistorySearch.Query)
	}
	if m.HistorySearchOpen {
		lines = append(lines, "Search  "+m.HistorySearchDraft+"▏", "Optional dates  from:YYYY-MM-DD  to:YYYY-MM-DD")
		if m.HistorySearchError != "" {
			lines = append(lines, m.HistorySearchError)
		}
		return ui.RenderWrappedControls("SEARCH HISTORY", lines, m.Width, "enter apply • ctrl+u clear • esc cancel")
	}
	previousDay := ""
	for index, entry := range entries[start:end] {
		played := entry.PlayedAt.Local()
		day := played.Format("2006-01-02")
		if showDates && previousDay != day {
			lines = append(lines, day)
			previousDay = day
		}
		prefix := ""
		if start+index == end-1 {
			prefix = "▶ "
		}
		lines = append(lines, prefix+played.Format("15:04:05")+"  "+ui.ListeningEntryLabel(entry))
	}
	if start == end {
		lines = append(lines, "No listening entries in this filter.")
	}
	if status != "" {
		lines = append(lines, status)
	}
	return ui.RenderWrappedControls("HISTORY", lines, m.Width, footer)
}
