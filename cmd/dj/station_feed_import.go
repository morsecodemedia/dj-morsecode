package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationFeedImport struct {
	Open, Editing, Review bool
	Location, Status      string
	Index                 int
	Request               uint64
	Choices               []radio.Station
	Selected              map[int]bool
	Cancel                context.CancelFunc
}

type stationFeedImportMsg struct {
	Request uint64
	Choices []radio.Station
	Skipped int
	Err     error
}

func (m model) openStationFeedImport() model {
	m = m.leaveCommandMode()
	m.FeedImport = stationFeedImport{Open: true, Editing: true, Request: m.FeedImport.Request + 1}
	return m
}

func (m model) receiveStationFeedImport(msg stationFeedImportMsg) model {
	v := &m.FeedImport
	if !v.Open || msg.Request != v.Request || v.Cancel == nil {
		return m
	}
	v.Cancel()
	v.Cancel = nil
	if msg.Err != nil {
		v.Status, v.Editing = msg.Err.Error(), true
		return m
	}
	v.Choices, v.Selected = msg.Choices, make(map[int]bool)
	v.Status = fmt.Sprintf("%d new stations · %d invalid or duplicate entries skipped", len(msg.Choices), msg.Skipped)
	return m
}

func (m model) updateStationFeedImport(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.FeedImport
	switch key.String() {
	case "esc":
		if v.Review {
			v.Review, v.Index = false, 0
			return m, nil
		}
		if v.Cancel != nil {
			v.Cancel()
			v.Cancel = nil
		}
		v.Open = false
		return m, nil
	}
	if v.Cancel != nil {
		return m, nil
	}
	if v.Editing {
		if key.String() != "enter" {
			v.Location = editLine(v.Location, key)
			return m, nil
		}
		location := strings.TrimSpace(v.Location)
		if location == "" {
			return m, nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		v.Request++
		v.Cancel, v.Editing, v.Status = cancel, false, "Reading playlist…"
		request := v.Request
		return m, func() tea.Msg {
			feed, err := readStationFeedContext(ctx, location)
			if err != nil {
				return stationFeedImportMsg{Request: request, Err: err}
			}
			catalog, err := radio.OpenUserCatalog()
			if err != nil {
				return stationFeedImportMsg{Request: request, Err: err}
			}
			choices := newStationFeedChoices(feed, catalog.Stations(), io.Discard)
			return stationFeedImportMsg{Request: request, Choices: choices, Skipped: len(feed.proposals) - len(choices)}
		}
	}

	choices := v.Choices
	if v.Review {
		choices = v.selectedStations()
	}
	switch key.String() {
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(choices)-1))
	case " ":
		if !v.Review && len(choices) > 0 {
			if v.Selected[v.Index] {
				delete(v.Selected, v.Index)
			} else {
				v.Selected[v.Index] = true
			}
		}
	case "a":
		if !v.Review {
			v.Selected = make(map[int]bool, len(choices))
			for i := range choices {
				v.Selected[i] = true
			}
		}
	case "enter":
		if !v.Review && len(v.Selected) > 0 {
			v.Review, v.Index = true, 0
		}
	case "s":
		if !v.Review {
			return m, nil
		}
		catalog, err := radio.OpenUserCatalog()
		if err == nil {
			err = catalog.Add(choices)
		}
		if err != nil {
			v.Status = err.Error()
			return m, nil
		}
		radio.Stations = catalog.Stations()
		v.Open = false
		m.PlaybackStatus = fmt.Sprintf("Imported %d stations.", len(choices))
	}
	return m, nil
}

func (v stationFeedImport) selectedStations() []radio.Station {
	var stations []radio.Station
	for i, station := range v.Choices {
		if v.Selected[i] {
			stations = append(stations, station)
		}
	}
	return stations
}

func (m model) renderStationFeedImport() string {
	v := m.FeedImport
	title, footer := "IMPORT M3U", "space select • a select all • enter review • esc back"
	var rows []string
	switch {
	case v.Editing:
		footer = "enter load • esc cancel"
		rows = append(rows, "Local path or playlist URL", v.Location+"▏")
	case v.Cancel != nil:
		footer = "esc cancel"
	default:
		choices := v.Choices
		if v.Review {
			title, footer = "REVIEW M3U IMPORT", "s save • esc edit selection"
			choices = v.selectedStations()
		}
		rows = append(rows, fmt.Sprintf("%d selected", len(v.Selected)))
		count := max(1, m.visibleListRows(footer, 2)/2)
		start := min(max(0, v.Index-count/2), max(0, len(choices)-count))
		for i, station := range choices[start:min(len(choices), start+count)] {
			label := "○ " + station.Name
			if v.Review || v.Selected[start+i] {
				label = "✓ " + station.Name
			}
			if start+i == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label, station.StreamURL)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
