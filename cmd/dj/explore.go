package main

import (
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func (m model) automaticExclusions() []string {
	return slices.Concat(m.FailedStationIDs, m.HiddenStations.IDs(), m.programmingExclusions())
}

func (m model) adjacentVisibleStation(id string, step func(string) (*radio.Station, bool)) (*radio.Station, bool) {
	for range len(radio.Stations) {
		next, ok := step(id)
		if !ok {
			break
		}
		if !m.HiddenStations.Contains(next.ID) {
			return next, true
		}
		id = next.ID
	}
	return nil, false
}

func (m model) toggleHiddenStation(station radio.Station) model {
	if m.HiddenStations == nil {
		m.PlaybackStatus = "Hidden stations are unavailable."
		return m
	}
	if err := m.HiddenStations.Toggle(station.ID); err != nil {
		m.PlaybackStatus = err.Error()
	} else if m.HiddenStations.Contains(station.ID) {
		m.PlaybackStatus = "Hidden: " + station.Name
	} else {
		m.PlaybackStatus = "Unhidden: " + station.Name
	}
	return m
}

func (m model) exploreStation(action controls.Action) model {
	m = m.leaveCommandMode()
	current, ok := m.CurrentStation()
	if !ok || !m.ActiveIntent.Active() {
		m.PlaybackStatus = "Start a vibe, mood, or genre to explore other stations."
		return m
	}
	kind := radio.Encore
	reason := "Encore chose the same genre at nearby energy."
	switch action {
	case controls.ActionSurpriseMe:
		kind = radio.Surprise
		reason = "Surprise Me favored a less recently heard station within this session."
	case controls.ActionGoDeeper:
		kind = radio.Deeper
		reason = "Go Deeper favored a less-heard station with a related genre or tags."
	}
	listening := make(map[string]radio.StationListening)
	if m.ObservationHistory != nil {
		for _, event := range m.ObservationHistory.StationOutcomes() {
			if event.Kind == observation.StationTuneConfirmed {
				value := listening[event.StationID]
				value.Tunes++
				if event.ObservedAt.After(value.Last) {
					value.Last = event.ObservedAt
				}
				listening[event.StationID] = value
			}
		}
	}
	station, ok := radio.Explore(kind, *current, m.activeStationCriteria(), m.StationHistory, radio.ChooseOptions{
		RecentLimit: m.StationVariety.recent(), Chooser: radio.RandomCandidate, ExcludeIDs: m.automaticExclusions(),
	}, listening)
	if !ok {
		m.PlaybackStatus = "No eligible station fits this detour."
		return m
	}
	return m.tuneWithReasons(station, []string{reason})
}
