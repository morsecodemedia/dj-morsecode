package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) stationPickerItems() []radio.Station {
	if !m.FavoriteStationsOnly {
		return radio.Stations
	}
	var stations []radio.Station
	for _, station := range radio.Stations {
		if m.Favorites.Contains(station.ID) {
			stations = append(stations, station)
		}
	}
	return stations
}

func (m model) renderStationPicker() string {
	status := ""
	if m.FavoritesError != nil {
		status = m.FavoritesError.Error()
	}
	return ui.RenderStationPicker(
		m.stationPickerItems(), m.Favorites, m.StationIndex,
		m.Width, m.Height, m.FavoriteStationsOnly, status,
	)
}

func (m model) updateStationPicker(key string) model {
	stations := m.stationPickerItems()

	switch key {
	case "esc":
		m.StationPickerOpen = false
	case "up", "k":
		m.StationIndex = max(0, m.StationIndex-1)
	case "down", "j":
		m.StationIndex = min(m.StationIndex+1, max(0, len(stations)-1))
	case "f":
		if m.Favorites != nil && m.StationIndex < len(stations) {
			m.FavoritesError = m.Favorites.Toggle(stations[m.StationIndex].ID)
			if m.FavoriteStationsOnly && m.FavoritesError == nil {
				m.StationIndex = min(m.StationIndex, max(0, len(stations)-2))
			}
		}
	case "enter":
		if m.StationIndex >= len(stations) {
			return m
		}
		station := stations[m.StationIndex]
		if err := m.Player.Load(station.StreamURL); err != nil {
			return m
		}
		m.SourceMedia = source.MediaItem{}
		m.observeStation(observation.StationTuneRequested, station.ID)
		m.ActiveIntent = radio.Intent{}
		m.PendingStationID = station.ID
		m.PendingSince = time.Now()
		m.StationPickerOpen = false
		m.FailedStationIDs = nil
	}

	return m
}
