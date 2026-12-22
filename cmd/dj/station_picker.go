package main

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) stationPickerItems() []radio.Station {
	var stations []radio.Station
	for _, station := range radio.Stations {
		if m.HiddenStations.Contains(station.ID) == m.HiddenStationsOnly &&
			(!m.FavoriteStationsOnly || m.Favorites.Contains(station.ID)) &&
			(!m.SpokenStationsOnly || station.SpokenWord()) && m.matchesStationSearch(station) {
			stations = append(stations, station)
		}
	}
	return stations
}

func (m model) renderStationPicker() string {
	status := m.PlaybackStatus
	if m.HiddenStationsError != nil {
		status = m.HiddenStationsError.Error()
	}
	if m.FavoritesError != nil {
		status = m.FavoritesError.Error()
	}
	if m.EditingStationSearch || m.StationSearch != "" {
		status = "Search  " + m.StationSearch
		if m.EditingStationSearch {
			status += "▏  • enter done"
		}
	}
	return ui.RenderStationPicker(
		m.stationPickerItems(), m.Favorites, m.StationIndex,
		m.Width, m.Height, m.FavoriteStationsOnly, m.HiddenStationsOnly, m.SpokenStationsOnly, status, m.StationSearch != "",
	)
}

func (m model) updateStationPicker(key string) model {
	stations := m.stationPickerItems()

	switch key {
	case "/":
		m.EditingStationSearch = true
	case "esc":
		if m.StationSearch != "" {
			m.StationSearch = ""
			m.StationIndex = 0
		} else {
			m.StationPickerOpen = false
		}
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
	case "d":
		if m.StationIndex < len(stations) {
			m = m.toggleHiddenStation(stations[m.StationIndex])
			m.StationIndex = min(m.StationIndex, max(0, len(m.stationPickerItems())-1))
		}
	case "e":
		if m.StationIndex < len(stations) {
			return m.openStationEditor(stations[m.StationIndex].ID)
		}
	case "l":
		if m.StationIndex < len(stations) {
			return m.toggleStationFeedback(stations[m.StationIndex].ID)
		}
	case "enter":
		if m.StationIndex >= len(stations) {
			return m
		}
		var loaded bool
		m, loaded = m.loadStation(stations[m.StationIndex])
		if !loaded {
			return m
		}
		m.ActiveIntent = radio.Intent{}
		m.StationPickerOpen = false
		m.FailedStationIDs = nil
	}

	return m
}

func (m model) matchesStationSearch(station radio.Station) bool {
	searchable := strings.ToLower(station.Name + " " + station.Genre + " " + strings.Join(station.Tags, " "))
	for _, word := range strings.Fields(strings.ToLower(m.StationSearch)) {
		if !strings.Contains(searchable, word) {
			return false
		}
	}
	return true
}

func editLine(value string, key tea.KeyMsg) string {
	switch key.Type {
	case tea.KeyBackspace, tea.KeyCtrlH:
		runes := []rune(value)
		return string(runes[:max(0, len(runes)-1)])
	case tea.KeyCtrlU:
		return ""
	case tea.KeySpace, tea.KeyRunes:
		input := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, string(key.Runes))
		if len(value)+len(input) <= 4096 {
			return value + input
		}
	}
	return value
}
