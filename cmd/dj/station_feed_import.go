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
	Open, Editing, Review          bool
	Refreshing, External           bool
	ExternalCatalogs               []string
	KnownFeeds                     []string
	RefreshPlan                    *stationFeedRefresh
	RefreshExcluded, RemoveMissing map[int]bool
	ConfirmRemovals                bool
	Location, Status               string
	Index                          int
	Request                        uint64
	Choices                        []radio.Station
	Selected                       map[int]bool
	Cancel                         context.CancelFunc
}

type stationFeedRefresh struct {
	Catalog       *radio.Catalog
	External      bool
	BaselinePath  string
	Baseline      catalogBaseline
	Publisher     catalogBaseline
	Conflicts     map[string][]string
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
	m.FeedImport.ExternalCatalogs, _ = readExternalCatalogList()
	return m
}

func isKnownStationFeed(station radio.Station) bool {
	if strings.HasPrefix(station.FeedItemID, externalFeedPrefix) {
		return false
	}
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
		v.RefreshExcluded, v.RemoveMissing = make(map[int]bool), make(map[int]bool)
		v.Status = fmt.Sprintf("%d added or changed · %d missing", len(msg.Refresh.Upserts), len(msg.Refresh.Missing))
		return m
	}
	v.Choices, v.Selected = msg.Choices, make(map[int]bool)
	v.Status = fmt.Sprintf("%d new stations · %d invalid or duplicate entries skipped", len(msg.Choices), msg.Skipped)
	return m
}

func (m model) updateStationFeedImport(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.FeedImport
	if v.ConfirmRemovals && key.String() == "esc" {
		v.ConfirmRemovals = false
		return m, nil
	}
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
		case "ctrl+e":
			v.External = !v.External
			v.Location = ""
			return m, nil
		case "tab":
			v.Refreshing = !v.Refreshing
			return m, nil
		case "ctrl+r":
			items := v.KnownFeeds
			if v.External {
				items = v.ExternalCatalogs
			}
			if len(items) > 0 {
				v.Refreshing = true
				index := slices.Index(items, v.Location)
				v.Location = items[(index+1)%len(items)]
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
		request, refreshing, external := v.Request, v.Refreshing, v.External
		return m, func() tea.Msg {
			if external {
				plan, err := planExternalCatalog(ctx, location)
				return stationFeedImportMsg{Request: request, Refresh: plan, Err: err}
			}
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
		return m.renderStationFeedRefresh()
	}
	title, footer := "IMPORT M3U", "space select • a select all • enter review • esc back"
	var rows []string
	switch {
	case v.Editing:
		footer = "tab import/refresh • ctrl+e external catalog • ctrl+r saved feed • enter load • esc cancel"
		if v.External {
			return ui.RenderWrappedControls("EXTERNAL CATALOGS", []string{"Portable JSON path or public URL", v.Location + "▏", v.Status}, m.Width, "ctrl+e M3U • ctrl+r saved catalog • enter review • esc back")
		}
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
	if plan.External {
		m.CatalogConflicts = plan.Conflicts
	}
	if (v.ConfirmRemovals && key != "y") || (!v.ConfirmRemovals && key == "y") {
		return m
	}
	switch key {
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(plan.Upserts)+len(plan.Missing)-1))
	case " ":
		if v.Index < len(plan.Upserts) {
			if v.RefreshExcluded == nil {
				v.RefreshExcluded = make(map[int]bool)
			}
			v.RefreshExcluded[v.Index] = !v.RefreshExcluded[v.Index]
		} else if i := v.Index - len(plan.Upserts); i < len(plan.Missing) {
			if v.RemoveMissing == nil {
				v.RemoveMissing = make(map[int]bool)
			}
			v.RemoveMissing[i] = !v.RemoveMissing[i]
		}
	case "b":
		if plan.External {
			if err := rememberExternalCatalog(plan.Origin); err != nil {
				v.Status = err.Error()
			} else {
				v.Status = "External catalog saved for refresh."
			}
		}
	case "s", "y":
		var selected []radio.Station
		for i, station := range plan.Upserts {
			if !v.RefreshExcluded[i] {
				selected = append(selected, station)
			}
		}
		var removals []string
		for i, id := range plan.Missing {
			if v.RemoveMissing[i] {
				removals = append(removals, id)
			}
		}
		if len(removals) > 0 && !v.ConfirmRemovals {
			v.ConfirmRemovals = true
			return m
		}
		if len(selected)+len(removals) == 0 && !plan.External {
			v.Status = "No changes selected."
			return m
		}
		v.ConfirmRemovals = false
		if len(selected)+len(removals) > 0 {
			if err := saveRecovery("before station refresh"); err != nil {
				v.Status = err.Error()
				return m
			}
			if err := plan.Catalog.RefreshFeed(plan.Origin, selected, removals); err != nil {
				v.Status = err.Error()
				return m
			}
			radio.Stations = plan.Catalog.Stations()
		}
		if plan.External {
			for i, station := range plan.Upserts {
				if v.RefreshExcluded[i] {
					delete(plan.Publisher, station.FeedItemID)
				}
			}
			for id, station := range plan.Publisher {
				plan.Baseline[id] = station
			}
			if err := saveStateJSON(plan.BaselinePath, plan.Baseline); err != nil {
				v.Status = "Catalog saved, but publisher baseline failed: " + safeDiagnostic(err.Error())
				return m
			}
		}
		v.Open = false
		m.PlaybackStatus = fmt.Sprintf("Saved %d station changes and removed %d missing stations.", len(selected), len(removals))
	}
	return m
}

func (m model) renderStationFeedRefresh() string {
	v := m.FeedImport
	plan := v.RefreshPlan
	title := "REVIEW M3U REFRESH"
	if plan.External {
		title = "REVIEW EXTERNAL CATALOG"
	}
	if v.ConfirmRemovals {
		count := 0
		for _, selected := range v.RemoveMissing {
			if selected {
				count++
			}
		}
		return ui.RenderWrappedControls(title, []string{fmt.Sprintf("Remove %d selected missing stations and save selected updates?", count)}, m.Width, "y confirm removals • esc review")
	}
	footer := "space toggle • s save • ↑/↓ select • esc back"
	if plan.External {
		footer = "b remember catalog • " + footer
	}
	var rows, details []string
	stations := make(map[string]radio.Station)
	for _, station := range plan.Catalog.Stations() {
		stations[station.ID] = station
	}
	for i, station := range plan.Upserts {
		label := "Add " + station.Name
		if old, exists := stations[station.ID]; exists {
			label = "Update " + station.Name
			if v.Index == i {
				if plan.External {
					if fields := plan.Conflicts[station.ID]; len(fields) > 0 {
						details = append(details, "Kept local values for: "+strings.Join(fields, ", "))
					}
					var diff bytes.Buffer
					if showCatalogChanges(&diff, old, station) == nil {
						details = append(details, strings.Split(strings.TrimSpace(diff.String()), "\n")...)
					}
				} else {
					details = append(details, "Previous "+old.StreamURL)
				}
			}
		}
		if v.Index == i {
			details = append(details, "Next "+station.StreamURL)
		}
		mark := "✓ "
		if v.RefreshExcluded[i] {
			mark = "○ "
		}
		rows = append(rows, mark+label+" ["+station.ID+"]")
	}
	for i, id := range plan.Missing {
		label := "Keep missing "
		if v.RemoveMissing[i] {
			label = "Remove missing "
		}
		rows = append(rows, label+id)
	}
	if len(rows) == 0 {
		rows = append(rows, plan.Rows...)
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	var wrapped []string
	for _, line := range details {
		wrapped = append(wrapped, strings.Split(ansi.Hardwrap(ui.PlainLine(line), width, false), "\n")...)
	}
	count := m.visibleListRows(footer, min(4, len(wrapped))+1)
	start := min(max(0, v.Index-count/2), max(0, len(rows)-count))
	rows = rows[start:min(start+count, len(rows))]
	if v.Index >= start && v.Index-start < len(rows) {
		rows[v.Index-start] = "▶ " + rows[v.Index-start]
	}
	rows = append(rows, wrapped...)
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
