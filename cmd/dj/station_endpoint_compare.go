package main

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) openEndpointComparison() model {
	if id := m.selectedHealthStation(); id != "" {
		m = m.openStationEditor(id)
		if m.Editor.Catalog != nil {
			m.Editor.Compare = true
			m.Directory.PreviewStatus = ""
		}
	}
	return m
}

func (m model) updateEndpointComparison(key string) (tea.Model, tea.Cmd) {
	e := &m.Editor
	rows := e.After.Endpoints(radio.StreamPreference{})
	switch key {
	case "esc":
		m.stopStationPreview()
		m.Editor = stationEditor{}
	case "up", "k", "down", "j":
		m.stopStationPreview()
		m.Directory.PreviewStatus = ""
		if key == "up" || key == "k" {
			e.Endpoint = max(0, e.Endpoint-1)
		} else {
			e.Endpoint = min(len(rows)-1, e.Endpoint+1)
		}
	case "[", "]":
		delta := 1
		if key == "[" {
			delta = -1
		}
		target := e.Endpoint + delta
		if target >= 0 && target < len(rows) {
			rows[e.Endpoint], rows[target] = rows[target], rows[e.Endpoint]
			e.After.StreamURL, e.After.BackupURLs = rows[0], rows[1:]
			e.Endpoint = target
		}
	case "u":
		if i := m.preferredHealthEndpoint(rows); i > 0 {
			rows = append([]string{rows[i]}, append(rows[:i:i], rows[i+1:]...)...)
			e.After.StreamURL, e.After.BackupURLs, e.Endpoint = rows[0], rows[1:], 0
			e.Compare, e.Review, e.Offset = false, true, 0
		}
	case "p":
		return m.toggleStationPreviewURL(rows[e.Endpoint])
	case "enter":
		m.stopStationPreview()
		m.Directory.PreviewStatus = ""
		if len(e.changes()) > 0 {
			e.Compare, e.Review, e.Offset = false, true, 0
		}
	}
	return m, nil
}

func (m model) renderEndpointComparison() string {
	e := m.Editor
	addresses := e.After.Endpoints(radio.StreamPreference{})
	footer := "p preview/stop • [/] reorder • enter review • esc back"
	if m.Height > 0 && m.Height <= 9 {
		footer = "p preview • [/] move • ↵ review • esc"
	}
	suggestion := m.preferredHealthEndpoint(addresses)
	if suggestion > 0 {
		footer = "u review suggested backup • " + footer
	}
	reserved := 1
	if m.Directory.PreviewStatus != "" {
		reserved++
	}
	count := max(1, m.visibleListRows(footer, reserved)/2)
	start := min(max(0, e.Endpoint-count/2), max(0, len(addresses)-count))
	rows := []string{e.After.Name}
	for i, address := range addresses[start:min(len(addresses), start+count)] {
		index := i + start
		label := fmt.Sprintf("Backup %d", index)
		if index == 0 {
			label = "Primary"
		}
		if index == e.Endpoint {
			label = "▶ " + label
		}
		if m.ObservationHistory != nil {
			if latest, ok := m.ObservationHistory.EndpointOutcomes(e.After.ID)[address]; ok {
				label += fmt.Sprintf(" • %s %s", latest.Status, latest.At.Local().Format("01-02 15:04"))
				stats := m.ObservationHistory.EndpointReliability(e.After.ID, address)
				if stats.Started+stats.Failed+stats.Dropouts > 0 {
					label += fmt.Sprintf(" · %d/%d starts · %d drops", stats.Started, stats.Started+stats.Failed, stats.Dropouts)
				}
				if stats.Timed > 0 {
					label += " · avg " + stats.MeanStartup.Round(100*time.Millisecond).String()
				}
				if index == suggestion {
					label += " · suggested"
				}
			} else {
				label += " • Untested"
			}
		}
		rows = append(rows, label, address)
	}
	if m.Directory.PreviewStatus != "" {
		rows = append(rows, m.Directory.PreviewStatus)
	}
	return ui.RenderWrappedControls("COMPARE ENDPOINTS", rows, m.Width, footer)
}

func (m model) preferredHealthEndpoint(addresses []string) int {
	if m.ObservationHistory == nil || len(addresses) < 2 {
		return -1
	}
	id := m.Editor.After.ID
	base := m.ObservationHistory.EndpointReliability(id, addresses[0])
	if base.Started+base.Failed < 3 {
		return -1
	}
	pick := -1
	for i, address := range addresses[1:] {
		stats := m.ObservationHistory.EndpointReliability(id, address)
		if stats.Started+stats.Failed >= 3 && stats.Dropouts <= base.Dropouts &&
			stats.Started*(base.Started+base.Failed) > base.Started*(stats.Started+stats.Failed) {
			base, pick = stats, i+1
		}
	}
	return pick
}
