package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationFeedImport struct {
	Open, Editing, Review bool
	Refreshing            bool
	KnownFeeds            []string
	RefreshPlan           *stationFeedRefresh
	Location, Status      string
	Index                 int
	Request               uint64
	Choices               []radio.Station
	Selected              map[int]bool
	Cancel                context.CancelFunc
}

type stationFeedRefresh struct {
	Catalog       *radio.Catalog
	Origin        string
	Upserts       []radio.Station
	Missing, Rows []string
}

type stationFeedImportMsg struct {
	Refresh *stationFeedRefresh
	Request uint64
	Choices []radio.Station
	Skipped int
	Err     error
}

func (m model) openStationFeedImport() model {
	m = m.leaveCommandMode()
	m.FeedImport = stationFeedImport{Open: true, Editing: true, Request: m.FeedImport.Request + 1}
	for _, station := range radio.Stations {
		if isKnownStationFeed(station) && !slices.Contains(m.FeedImport.KnownFeeds, station.ImportedFrom) {
			m.FeedImport.KnownFeeds = append(m.FeedImport.KnownFeeds, station.ImportedFrom)
		}
	}
	slices.Sort(m.FeedImport.KnownFeeds)
	return m
}

func isKnownStationFeed(station radio.Station) bool {
	origin := station.ImportedFrom
	if origin == "" || origin == station.StreamURL {
		return false
	}
	if station.FeedItemID != "" || filepath.IsAbs(origin) {
		return true
	}
	if address, err := radio.ParseStreamURL(origin); err == nil {
		extension := strings.ToLower(filepath.Ext(address.Path))
		return extension == ".m3u" || extension == ".m3u8"
	}
	return false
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
	if msg.Refresh != nil {
		v.RefreshPlan, v.Index = msg.Refresh, 0
		v.Status = fmt.Sprintf("%d added or changed · %d missing", len(msg.Refresh.Upserts), len(msg.Refresh.Missing))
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
	if v.RefreshPlan != nil {
		return m.updateStationFeedRefresh(key.String()), nil
	}
	if v.Editing {
		switch key.String() {
		case "tab":
			v.Refreshing = !v.Refreshing
			return m, nil
		case "ctrl+r":
			if len(v.KnownFeeds) > 0 {
				v.Refreshing = true
				index := slices.Index(v.KnownFeeds, v.Location)
				v.Location = v.KnownFeeds[(index+1)%len(v.KnownFeeds)]
			}
			return m, nil
		}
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
		request, refreshing := v.Request, v.Refreshing
		return m, func() tea.Msg {
			feed, err := readStationFeedContext(ctx, location)
			if err != nil {
				return stationFeedImportMsg{Request: request, Err: err}
			}
			catalog, err := radio.OpenUserCatalog()
			if err != nil {
				return stationFeedImportMsg{Request: request, Err: err}
			}
			if refreshing {
				var output bytes.Buffer
				upserts, missing := reviewStationFeed(feed, catalog.Stations(), &output)
				rows := strings.Split(strings.TrimSpace(output.String()), "\n")
				if len(upserts)+len(missing) == 0 {
					rows = append(rows, "No catalog changes.")
				}
				plan := &stationFeedRefresh{Catalog: catalog, Origin: feed.origin, Upserts: upserts, Missing: missing, Rows: rows}
				return stationFeedImportMsg{Request: request, Refresh: plan}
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
	if v.RefreshPlan != nil {
		footer := "s save, keep missing • p save and remove missing • ↑/↓ scroll • esc back"
		count := m.visibleListRows(footer, 1)
		wrapped := m.stationRefreshRows()
		start := min(v.Index, max(0, len(wrapped)-count))
		rows := append([]string{v.Status}, wrapped[start:min(len(wrapped), start+count)]...)
		return ui.RenderWrappedControls("REVIEW M3U REFRESH", rows, m.Width, footer)
	}
	title, footer := "IMPORT M3U", "space select • a select all • enter review • esc back"
	var rows []string
	switch {
	case v.Editing:
		footer = "tab import/refresh • ctrl+r saved feed • enter load • esc cancel"
		if v.Refreshing {
			title = "REFRESH M3U"
		}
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

func (m model) updateStationFeedRefresh(key string) model {
	v := &m.FeedImport
	plan := v.RefreshPlan
	switch key {
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(m.stationRefreshRows())-1))
	case "s", "p":
		var removals []string
		if key == "p" {
			removals = plan.Missing
		}
		if len(plan.Upserts)+len(removals) == 0 {
			v.Status = "No changes to save."
			return m
		}
		if err := plan.Catalog.RefreshFeed(plan.Origin, plan.Upserts, removals); err != nil {
			v.Status = err.Error()
			return m
		}
		radio.Stations = plan.Catalog.Stations()
		v.Open = false
		m.PlaybackStatus = fmt.Sprintf("Saved %d station changes and removed %d missing stations.", len(plan.Upserts), len(removals))
	}
	return m
}

func (m model) stationRefreshRows() []string {
	width := m.Width
	if width <= 0 {
		width = 72
	}
	var rows []string
	for _, line := range m.FeedImport.RefreshPlan.Rows {
		rows = append(rows, strings.Split(ansi.Hardwrap(ui.PlainLine(line), width, false), "\n")...)
	}
	return rows
}
