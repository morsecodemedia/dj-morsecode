package main

import (
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
	"maps"
	"slices"
)

func (m model) stationHealthWarnings() []radio.StationHealthWarning {
	if m.ObservationHistory == nil {
		return nil
	}
	return radio.StationHealthWarnings(m.ObservationHistory.StationOutcomes())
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
	return ui.RenderStationHealth(warnings[start:end], selected-start, recent, m.Width, status)
}

func (m model) endpointHealthStations() []string {
	if m.ObservationHistory == nil {
		return nil
	}
	return m.ObservationHistory.EndpointStations()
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
	const footer = "e compare • enter retry • p promote backup • r repair • tab warnings • esc back"
	ids := m.endpointHealthStations()
	if len(ids) == 0 {
		return ui.RenderInfoList("ENDPOINT HEALTH", []string{"No observed station endpoints."}, m.Width, "tab warnings • esc back")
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
	outcomes := m.ObservationHistory.EndpointOutcomes(selected)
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
	return ui.RenderWrappedControls("ENDPOINT HEALTH", rows, m.Width, footer)
}
