package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func (m model) updateKey(
	msg tea.KeyMsg,
) (tea.Model, tea.Cmd) {

	key := msg.String()

	if m.MoodPickerOpen {

		switch key {

		case "esc":
			m.MoodPickerOpen = false
			return m, nil

		case "up", "k":

			if m.MoodIndex > 0 {
				m.MoodIndex--
			}

			return m, nil

		case "down", "j":

			if m.MoodIndex < len(radio.MoodFamilies)-1 {
				m.MoodIndex++
			}

			return m, nil

		case "enter":

			if len(radio.MoodFamilies) == 0 {
				return m, nil
			}

			family := radio.MoodFamilies[m.MoodIndex]
			intent := radio.MoodIntent(
				family,
			)
			m.FailedStationIDs = nil
			station, ok := radio.Choose(
				intent.Criteria,
				m.StationHistory,
				radio.ChooseOptions{
					AllowCurrent: m.CurrentStationID == "",
					RecentLimit:  3,
					Chooser:      radio.RandomCandidate,
					ExcludeIDs:   m.automaticExclusions(),
				},
			)
			if !ok {
				return m, nil
			}

			var loaded bool
			m, loaded = m.loadStation(station)
			if !loaded {
				return m, nil
			}

			m.ActiveIntent = intent
			m.MoodPickerOpen = false

			return m, nil

		}

		return m, nil

	}

	if m.GenrePickerOpen {

		genres := radio.Genres()

		switch key {

		case "esc":
			m.GenrePickerOpen = false
			return m, nil

		case "up", "k":

			if m.GenreIndex > 0 {
				m.GenreIndex--
			}

			return m, nil

		case "down", "j":

			if m.GenreIndex < len(genres)-1 {
				m.GenreIndex++
			}

			return m, nil

		case "enter":

			if len(genres) == 0 {
				return m, nil
			}

			genre := genres[m.GenreIndex]
			intent := radio.GenreIntent(
				genre,
			)
			m.FailedStationIDs = nil
			station, ok := radio.Choose(
				intent.Criteria,
				m.StationHistory,
				radio.ChooseOptions{
					AllowCurrent: m.CurrentStationID == "",
					RecentLimit:  3,
					Chooser:      radio.RandomCandidate,
					ExcludeIDs:   m.automaticExclusions(),
				},
			)
			if !ok {
				return m, nil
			}

			var loaded bool
			m, loaded = m.loadStation(station)
			if !loaded {
				return m, nil
			}

			m.ActiveIntent = intent
			m.GenrePickerOpen = false

			return m, nil

		}

		return m, nil

	}

	if m.VibePickerOpen {

		switch key {

		case "esc":
			m.VibePickerOpen = false
			return m, nil

		case "up", "k":

			if m.VibeIndex > 0 {
				m.VibeIndex--
			}

			return m, nil

		case "down", "j":

			if m.VibeIndex < len(radio.Presets)-1 {
				m.VibeIndex++
			}

			return m, nil

		case "enter":

			if len(radio.Presets) == 0 {
				return m, nil
			}

			preset := radio.Presets[m.VibeIndex]
			intent := radio.VibeIntent(
				preset,
			)
			m.FailedStationIDs = nil
			station, ok := radio.Choose(
				intent.Criteria,
				m.StationHistory,
				radio.ChooseOptions{
					AllowCurrent: m.CurrentStationID == "",
					RecentLimit:  3,
					Chooser:      radio.RandomCandidate,
					ExcludeIDs:   m.automaticExclusions(),
				},
			)
			if !ok {
				return m, nil
			}

			var loaded bool
			m, loaded = m.loadStation(station)
			if !loaded {
				return m, nil
			}

			m.ActiveIntent = intent
			m.VibePickerOpen = false

			return m, nil

		}

		return m, nil

	}

	if m.ObservationHistoryOpen {

		switch key {

		case "esc", "o":
			m.ObservationHistoryOpen = false
			return m, nil

		}

		return m, nil

	}

	if m.StationHealthOpen {
		switch key {
		case "esc", "s":
			m.StationHealthOpen = false
		case "up", "k":
			m.StationHealthIndex = max(0, m.StationHealthIndex-1)
		case "down", "j":
			m.StationHealthIndex = min(m.StationHealthIndex+1, m.maxStationHealthIndex())
		case "enter":
			m = m.retryUnhealthyStation()
		}
		return m, nil
	}

	if m.PlaybackInspectorOpen {
		switch key {
		case "esc", "p":
			m.PlaybackInspectorOpen = false
		case "up", "k":
			m.PlaybackInspectorOffset = max(0, m.PlaybackInspectorOffset-1)
		case "down", "j":
			m.PlaybackInspectorOffset = min(m.PlaybackInspectorOffset+1, max(0, len(m.playbackInspectorRows())-m.infoListRows()))
		}
		return m, nil
	}

	if m.SessionSummariesOpen {
		switch key {
		case "esc", "u":
			m.SessionSummariesOpen = false
		case "up", "k":
			m.SessionSummariesOffset = max(0, m.SessionSummariesOffset-1)
		case "down", "j":
			m.SessionSummariesOffset = min(m.SessionSummariesOffset+1, max(0, len(m.sessionSummaries())-1))
		}
		return m, nil
	}
	if m.HistoryDetail != nil {
		switch key {
		case "esc", "h":
			m.HistoryDetail = nil
		case "r":
			m = m.playHistoryDetail()
		}
		return m, nil
	}

	if m.ListeningHistoryOpen {

		switch key {

		case "esc", "h":
			m.ListeningHistoryOpen = false

		case "enter":
			entries := m.filteredListeningEntries()
			if len(entries) > 0 {
				entry := entries[len(entries)-1-min(m.ListeningHistoryOffset, len(entries)-1)]
				m.HistoryDetail = &entry
			}

		case "tab":
			m.ListeningHistoryFilter = (m.ListeningHistoryFilter + 1) % len(historyFilters)
			m.ListeningHistoryOffset = 0

		case "up", "k":
			m.ListeningHistoryOffset = min(m.ListeningHistoryOffset+1, m.maxListeningHistoryOffset())

		case "down", "j":
			m.ListeningHistoryOffset = max(m.ListeningHistoryOffset-1, 0)
		}

		return m, nil

	}

	if m.StationPickerOpen {
		return m.updateStationPicker(key), nil
	}

	if m.YouTubePickerOpen {

		items := youtubeItems()

		switch key {

		case "esc":

			m.YouTubePickerOpen = false
			return m, nil

		case "up", "k":

			if m.YouTubeIndex > 0 {
				m.YouTubeIndex--
			}

			return m, nil

		case "down", "j":

			if m.YouTubeIndex <
				len(items)-1 {

				m.YouTubeIndex++
			}

			return m, nil

		case "enter":

			if len(items) == 0 {
				return m, nil
			}

			item :=
				items[m.YouTubeIndex]

			// Playlists are catalog references,
			// not directly supported here yet.
			if item.Kind !=
				source.MediaVideo {

				return m, nil
			}

			var loaded bool
			m, loaded = m.loadSourceMedia(item)
			if !loaded {
				return m, nil
			}

			m.YouTubePickerOpen =
				false

			return m, nil
		}

		return m, nil
	}

	if m.homeActive() &&
		m.CommandMode == controls.ModeNone {

		switch key {
		case "h":
			return m.applyControlAction(controls.ActionOpenHistory)

		case "up", "k":

			if m.HomeIndex > 0 {
				m.HomeIndex--
			}

			return m, nil

		case "down", "j":

			if m.HomeIndex <
				len(homeItems)-1 {

				m.HomeIndex++
			}

			return m, nil

		case "enter":

			if len(homeItems) == 0 {
				return m, nil
			}

			if m.HomeIndex < 0 ||
				m.HomeIndex >= len(homeItems) {

				m.HomeIndex = 0
			}

			return m.applyControlAction(
				homeItems[m.HomeIndex].
					Action,
			)

		}

	}

	action := controls.Resolve(
		m.CommandMode,
		key,
	)

	return m.applyControlAction(
		action,
	)

}
