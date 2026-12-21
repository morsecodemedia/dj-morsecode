package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) stationHealthWarnings() []radio.StationHealthWarning {
	if m.ObservationHistory == nil {
		return nil
	}
	return radio.StationHealthWarnings(m.ObservationHistory.StationOutcomes())
}

func (m model) maxStationHealthIndex() int {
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
	warnings := m.stationHealthWarnings()
	if len(warnings) == 0 {
		return m
	}
	id := warnings[min(m.StationHealthIndex, len(warnings)-1)].StationID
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
	warnings := m.stationHealthWarnings()
	rows := max(1, m.infoListRows()-3)
	selected := min(m.StationHealthIndex, max(0, len(warnings)-1))
	start := min(max(0, selected-rows/2), max(0, len(warnings)-rows))
	end := min(len(warnings), start+rows)

	var recent []observation.StationObservation
	if len(warnings) > 0 {
		recent = m.recentStationOutcomes(warnings[selected].StationID)
	}
	status := m.PlaybackStatus
	if m.ObservationHistory != nil && m.ObservationHistory.Err() != nil {
		status = "History storage error: " + m.ObservationHistory.Err().Error()
	}
	return ui.RenderStationHealth(warnings[start:end], selected-start, recent, m.Width, status)
}
