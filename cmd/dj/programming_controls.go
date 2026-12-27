package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type programmingControls struct {
	Open, Editing             bool
	Input, Status             string
	Policy                    int
	Stations, Genres, Artists []string
}

var recoveryLabels = []string{"Try configured endpoints, then advance programmed radio", "Retry this station, then stop", "Stop after the current endpoint fails"}

func (m model) updateProgrammingControls(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.ProgrammingControls
	if v.Editing {
		switch key.String() {
		case "esc":
			v.Editing = false
		case "enter":
			kind, value, ok := strings.Cut(strings.TrimSpace(v.Input), " ")
			value = strings.TrimSpace(value)
			if !ok || value == "" {
				v.Status = "Enter station ID, genre NAME, or artist NAME."
				return m, nil
			}
			var target *[]string
			switch strings.ToLower(kind) {
			case "station":
				target = &v.Stations
			case "genre":
				target = &v.Genres
			case "artist":
				target = &v.Artists
			default:
				v.Status = "Choose station, genre, or artist."
				return m, nil
			}
			if i := slices.IndexFunc(*target, func(old string) bool { return strings.EqualFold(value, old) }); i >= 0 {
				*target = slices.Delete(slices.Clone(*target), i, i+1)
				v.Status = "Session exclusion removed."
			} else {
				*target = append(slices.Clone(*target), value)
				v.Status = "Session exclusion added."
			}
			v.Editing = false
		default:
			v.Input = editLine(v.Input, key)
		}
		return m, nil
	}
	switch key.String() {
	case "esc":
		v.Open = false
	case "r":
		v.Policy = (v.Policy + 1) % len(recoveryLabels)
	case "a":
		v.Editing = true
		v.Input = ""
	case "x":
		v.Stations, v.Genres, v.Artists = nil, nil, nil
	}
	return m, nil
}

func (m model) renderProgrammingControls() string {
	v := m.ProgrammingControls
	rows := []string{recoveryLabels[v.Policy]}
	if v.Editing {
		return ui.RenderWrappedControls("PROGRAMMING RULES", append(rows, "Rule  "+v.Input+"▏", v.Status), m.Width, "↵ toggle rule • esc cancel")
	}
	if len(v.Stations) > 0 {
		rows = append(rows, "Stations · "+strings.Join(v.Stations, ", "))
	}
	if len(v.Genres) > 0 {
		rows = append(rows, "Genres · "+strings.Join(v.Genres, ", "))
	}
	if len(v.Artists) > 0 {
		rows = append(rows, "Artists · "+strings.Join(v.Artists, ", "))
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("PROGRAMMING RULES", rows, m.Width, "a toggle exclusion • x clear • r recovery policy • esc")
}

func (m model) programmingExclusions() []string {
	v := m.ProgrammingControls
	contains := func(items []string, value string) bool {
		return slices.ContainsFunc(items, func(candidate string) bool { return strings.EqualFold(candidate, value) })
	}
	excluded := slices.Clone(v.Stations)
	for _, station := range radio.Stations {
		if contains(v.Genres, station.Genre) {
			excluded = append(excluded, station.ID)
		}
	}
	if len(v.Artists) > 0 && m.ObservationHistory != nil {
		for _, listen := range m.ObservationHistory.RadioListens() {
			if contains(v.Artists, listen.Artist) && !slices.Contains(excluded, listen.StationID) {
				excluded = append(excluded, listen.StationID)
			}
		}
	}
	return excluded
}

func (m model) renderRotationPreview() string {
	rows := []string{}
	if !m.ActiveIntent.Active() {
		rows = append(rows, "Start a programmed radio session to preview rotation.")
	}
	if m.ActiveIntent.Active() {
		intent := m.ActiveIntent
		if m.DJSet.active() {
			intent, _ = m.DJSet.stageIntent(m.DJSet.Phase)
		}
		if len(m.StationReasons) > 0 {
			rows = append(rows, "Current pick · "+strings.Join(m.StationReasons, " · "))
		}
		excluded := m.automaticExclusions()
		ruleExclusions := m.programmingExclusions()
		var blocked []string
		shown := 0
		for _, station := range radio.Match(intent.Criteria) {
			if slices.Contains(ruleExclusions, station.ID) && len(blocked) < 4 {
				blocked = append(blocked, station.Name)
			}
			if shown >= 5 || station.ID == m.CurrentStationID || slices.Contains(excluded, station.ID) {
				continue
			}
			rows = append(rows, station.Name+" · "+strings.Join(matchedCriteria(intent, station), " · "))
			shown++
		}
		if shown == 0 {
			rows = append(rows, "No eligible alternate stations.")
		}
		if len(blocked) > 0 {
			rows = append(rows, "Excluded by session rules · "+strings.Join(blocked, ", "))
		}
		if !m.LastStationConfirmedAt.IsZero() {
			remaining := time.Until(m.LastStationConfirmedAt.Add(stationRotationInterval))
			label := fmt.Sprintf("Rotation due in %s", max(0, remaining).Round(time.Second))
			if !m.StationRotation.Deadline.IsZero() {
				label = "Waiting for a track boundary or the two-minute limit."
			}
			rows = append([]string{label}, rows...)
		}
	}
	return ui.RenderWrappedControls("ROTATION PREVIEW", rows, m.Width, "a toggle rule • r view rules • esc back")
}
