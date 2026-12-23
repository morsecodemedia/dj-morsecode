package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) updateStationHealth(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.DuplicateReview.Open {
		return m.updateStationDuplicates(msg.String())
	}
	if m.HealthSearchOpen {
		switch msg.String() {
		case "esc":
			m.HealthSearchOpen = false
		case "enter":
			m.HealthSearchOpen = false
			m.HealthSearch = strings.TrimSpace(m.HealthSearchDraft)
			m.StationHealthIndex = 0
		default:
			m.HealthSearchDraft = editLine(m.HealthSearchDraft, msg)
		}
		return m, nil
	}
	switch msg.String() {
	case "esc", "s":
		m.StationHealthOpen = false
	case "/":
		m.HealthSearchOpen, m.HealthSearchDraft = true, m.HealthSearch
	case "tab":
		switch {
		case !m.EndpointHealthOpen:
			m.EndpointHealthOpen = true
		case !m.UnobservedHealthOnly:
			m.UnobservedHealthOnly = true
		default:
			m.EndpointHealthOpen, m.UnobservedHealthOnly = false, false
		}
		m.StationHealthIndex = 0
	case "up", "k":
		m.StationHealthIndex = max(0, m.StationHealthIndex-1)
	case "down", "j":
		m.StationHealthIndex = min(m.StationHealthIndex+1, m.maxStationHealthIndex())
	case "enter":
		m = m.retryUnhealthyStation()
	case "r":
		m = m.openStationRepair()
	case "p":
		return m.openBackupPromotion()
	case "e":
		m = m.openEndpointComparison()
	case "d":
		m = m.openStationDuplicates()
	}
	return m, nil
}

func (m model) matchesHealthStation(id string) bool {
	if station, ok := radio.Find(id); ok {
		return matchesDiscovery(m.HealthSearch, id, station.Name, station.Genre, strings.Join(station.Tags, " "))
	}
	return matchesDiscovery(m.HealthSearch, id)
}

func (m model) stationHealthWarnings() []radio.StationHealthWarning {
	if m.ObservationHistory == nil {
		return nil
	}
	return slices.DeleteFunc(radio.StationHealthWarnings(m.ObservationHistory.StationOutcomes()), func(w radio.StationHealthWarning) bool {
		return !m.matchesHealthStation(w.StationID)
	})
}

func (m model) maxStationHealthIndex() int {
	if m.EndpointHealthOpen {
		return max(0, len(m.endpointHealthStations())-1)
	}
	return max(0, len(m.stationHealthWarnings())-1)
}

func (m model) recentStationOutcomes(stationID string) []observation.StationObservation {
	if m.ObservationHistory == nil {
		return nil
	}
	outcomes := m.ObservationHistory.StationOutcomes()
	var recent []observation.StationObservation
	for i := len(outcomes) - 1; i >= 0 && len(recent) < 3; i-- {
		if outcomes[i].StationID == stationID {
			recent = append(recent, outcomes[i])
		}
	}
	return recent
}

func (m model) retryUnhealthyStation() model {
	id := m.selectedHealthStation()
	if id == "" {
		return m
	}
	station, ok := radio.Find(id)
	if !ok {
		m.PlaybackStatus = "This station is no longer in the catalog."
		return m
	}
	next, started := m.loadStation(*station)
	if started {
		next.ActiveIntent = radio.Intent{}
		next.FailedStationIDs = nil
		next.StationHealthOpen = false
	}
	return next
}

func (m model) renderStationHealth() string {
	if m.DuplicateReview.Open {
		return m.renderStationDuplicates()
	}
	if m.HealthSearchOpen {
		return ui.RenderWrappedControls("SEARCH STATION HEALTH", []string{m.HealthSearchDraft + "▏"}, m.Width, "enter search • esc cancel")
	}
	if m.EndpointHealthOpen {
		return m.renderEndpointHealth()
	}
	warnings := m.stationHealthWarnings()
	status := m.PlaybackStatus
	if m.ObservationHistory != nil && m.ObservationHistory.Err() != nil {
		status = "History storage error: " + m.ObservationHistory.Err().Error()
	}
	reserved := 0
	if status != "" {
		reserved++
	}
	if m.HealthSearch != "" {
		reserved++
	}
	budget := m.visibleListRows(ui.StationHealthControls, reserved)
	selected := min(m.StationHealthIndex, max(0, len(warnings)-1))
	var recent []observation.StationObservation
	if len(warnings) > 0 && budget > 2 {
		recent = m.recentStationOutcomes(warnings[selected].StationID)
		recent = recent[:min(len(recent), budget-2)]
		if len(recent) > 0 {
			budget -= len(recent) + 1
		}
	}
	start := min(max(0, selected-budget/2), max(0, len(warnings)-budget))
	end := min(len(warnings), start+budget)
	return ui.RenderStationHealth(warnings[start:end], selected-start, recent, m.Width, status, m.HealthSearch)
}

func (m model) endpointHealthStations() []string {
	var observed map[string]bool
	if m.UnobservedHealthOnly && m.ObservationHistory != nil {
		observed = make(map[string]bool)
		for _, id := range m.ObservationHistory.EndpointStations() {
			observed[id] = true
		}
		for _, event := range m.ObservationHistory.StationOutcomes() {
			observed[event.StationID] = true
		}
	}
	var stations []radio.Station
	for _, station := range radio.Stations {
		if !observed[station.ID] && matchesDiscovery(m.HealthSearch, station.ID, station.Name, station.Genre, strings.Join(station.Tags, " ")) {
			stations = append(stations, station)
		}
	}
	slices.SortFunc(stations, func(a, b radio.Station) int {
		if order := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); order != 0 {
			return order
		}
		return cmp.Compare(a.ID, b.ID)
	})
	ids := make([]string, 0, len(stations))
	for _, station := range stations {
		ids = append(ids, station.ID)
	}
	return ids
}

func (m model) selectedHealthStation() string {
	if m.EndpointHealthOpen {
		ids := m.endpointHealthStations()
		if len(ids) > 0 {
			return ids[min(m.StationHealthIndex, len(ids)-1)]
		}
	} else {
		warnings := m.stationHealthWarnings()
		if len(warnings) > 0 {
			return warnings[min(m.StationHealthIndex, len(warnings)-1)].StationID
		}
	}
	return ""
}

func (m model) renderEndpointHealth() string {
	const footer = "/ search • tab filter • d duplicates • e compare • enter retry • p promote • r repair • esc back"
	title := "STATION HEALTH · ALL"
	if m.UnobservedHealthOnly {
		title = "STATION HEALTH · UNOBSERVED"
	}
	if m.HealthSearch != "" {
		title += " · " + m.HealthSearch
	}
	ids := m.endpointHealthStations()
	if len(ids) == 0 {
		return ui.RenderWrappedControls(title, []string{"No stations match this filter."}, m.Width, footer)
	}
	selected := m.selectedHealthStation()
	reserved := 0
	if m.PlaybackStatus != "" {
		reserved++
	}
	budget := m.visibleListRows(footer, reserved)
	count := max(1, budget/2)
	index := min(m.StationHealthIndex, len(ids)-1)
	start := min(max(0, index-count/2), max(0, len(ids)-count))
	var rows []string
	for _, id := range ids[start:min(len(ids), start+count)] {
		name := id
		if station, ok := radio.Find(id); ok {
			name = station.Name
		}
		if id == selected {
			name = "▶ " + name
		}
		rows = append(rows, name)
	}
	var outcomes map[string]observation.EndpointOutcome
	if m.ObservationHistory != nil {
		outcomes = m.ObservationHistory.EndpointOutcomes(selected)
	}
	addresses := slices.Sorted(maps.Keys(outcomes))
	if station, ok := radio.Find(selected); ok {
		addresses = station.Endpoints(radio.StreamPreference{})
	}
	for _, address := range addresses[:min(len(addresses), budget-len(rows))] {
		label := "untested"
		if event, ok := outcomes[address]; ok {
			label = fmt.Sprintf("%s %s", event.At.Local().Format("01-02 15:04"), event.Status)
		}
		rows = append(rows, label+" • "+address)
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
