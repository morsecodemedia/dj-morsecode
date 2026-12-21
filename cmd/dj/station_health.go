package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) stationHealthWarnings() []radio.StationHealthWarning {
	if m.ObservationHistory == nil {
		return nil
	}
	return radio.StationHealthWarnings(m.ObservationHistory.StationOutcomes())
}

func (m model) maxStationHealthOffset() int {
	return max(0, len(m.stationHealthWarnings())-m.infoListRows())
}

func (m model) renderStationHealth() string {
	warnings := m.stationHealthWarnings()
	rows := m.infoListRows()
	start := min(m.StationHealthOffset, max(0, len(warnings)-rows))
	end := min(len(warnings), start+rows)

	status := ""
	if m.ObservationHistory != nil && m.ObservationHistory.Err() != nil {
		status = "History storage error: " + m.ObservationHistory.Err().Error()
	}
	return ui.RenderStationHealth(warnings[start:end], m.Width, status)
}
