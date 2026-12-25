package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
	"strings"
)

type recordingConnectionView struct {
	Open   bool
	Index  int
	Status string
}

type connectionOpenedMsg struct{ Err error }

func (m model) recordingConnections() []metadata.RecordingConnection {
	rows := append([]metadata.RecordingConnection(nil), m.TrackContext.Connections...)
	for _, credit := range m.TrackContext.Credits {
		rows = append(rows, metadata.RecordingConnection{Name: credit.Name, Relation: credit.Role, URL: credit.URL, Provider: "MusicBrainz"})
	}
	return rows
}

func (m model) updateRecordingConnections(key string) (tea.Model, tea.Cmd) {
	v := &m.RecordingConnections
	rows := m.recordingConnections()
	switch key {
	case "esc":
		v.Open = false
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(rows)-1))
	case "enter":
		if v.Index < len(rows) {
			address := rows[v.Index].URL
			if strings.HasPrefix(address, "https://musicbrainz.org/") {
				return m, func() tea.Msg { return connectionOpenedMsg{openInBrowser(address)} }
			}
		}
	case "r":
		v.Open = false
		return m.openRelatedTracks(m.Song.Artist, m.Song.Title)
	}
	return m, nil
}

func (m model) renderRecordingConnections() string {
	v := m.RecordingConnections
	const footer = "↑↓ relation • ↵ source • r similar tracks • esc"
	var rows []string
	all := m.recordingConnections()
	if len(all) == 0 {
		rows = append(rows, "No sourced recording connections found.")
	}
	count := m.visibleListRows(footer, 1)
	start := min(max(0, v.Index-count/2), max(0, len(all)-count))
	for i, entry := range all[start:min(start+count, len(all))] {
		row := entry.Relation + " · " + entry.Name
		if entry.Artist != "" {
			row += " · " + entry.Artist
		}
		row += " · " + entry.Provider
		if start+i == v.Index {
			row = "▶ " + row
		}
		rows = append(rows, row)
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("RECORDING CONNECTIONS", rows, m.Width, footer)
}
