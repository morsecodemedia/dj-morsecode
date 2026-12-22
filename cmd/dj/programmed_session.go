package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type programmedSession struct {
	Intent    radio.Intent `json:"intent"`
	StationID string       `json:"station_id"`
}

func openProgrammedSession() (string, programmedSession, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", programmedSession{}, err
	}
	path := filepath.Join(dir, "dj-morsecode", "last-session.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, programmedSession{}, nil
	}
	if err != nil {
		return path, programmedSession{}, fmt.Errorf("read last session: %w", err)
	}
	var session programmedSession
	if err := json.Unmarshal(data, &session); err != nil {
		return path, programmedSession{}, fmt.Errorf("decode last session: %w", err)
	}
	return path, session, nil
}

func saveProgrammedSession(path string, session programmedSession) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".last-session-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(session)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (m model) rememberProgrammedSession() model {
	if !m.ActiveIntent.Active() || m.CurrentStationID == "" {
		return m
	}
	station, found := m.CurrentStation()
	if !found || !m.ActiveIntent.Criteria.Matches(*station) {
		return m
	}
	m.SavedSession = programmedSession{Intent: m.ActiveIntent, StationID: station.ID}
	if m.SessionPath != "" {
		if err := saveProgrammedSession(m.SessionPath, m.SavedSession); err != nil {
			m.PlaybackStatus = appendPlaybackStatus(m.PlaybackStatus, "Save last session: "+err.Error())
		}
	}
	return m
}

func (m model) startIntent(intent radio.Intent, preferredID string) model {
	if !intent.Active() {
		return m
	}
	m.FailedStationIDs = nil
	station, found := radio.Find(preferredID)
	if !found || m.HiddenStations.Contains(preferredID) || !intent.Criteria.Matches(*station) {
		choice, ok := radio.Choose(intent.Criteria, m.StationHistory, radio.ChooseOptions{
			AllowCurrent: m.CurrentStationID == "", RecentLimit: 3, Chooser: m.preferredStationChooser(),
			ExcludeIDs: m.automaticExclusions(),
		})
		if !ok {
			m.PlaybackStatus = "No available station fits " + intent.Name + "."
			return m
		}
		station = &choice
	}
	next, loaded := m.loadStation(*station)
	if loaded {
		next.ActiveIntent = intent
		next.VibePickerOpen = false
		next.MoodPickerOpen = false
		next.GenrePickerOpen = false
		next.PinnedPickerOpen = false
	}
	return next
}

func (m model) programmedStation() (radio.Station, bool) {
	if m.PendingEntryID != 0 {
		return radio.Station{}, false
	}
	excluded := m.automaticExclusions()
	if m.CurrentStationID != "" {
		excluded = append(excluded, m.CurrentStationID)
	}
	return radio.Choose(m.ActiveIntent.Criteria, m.StationHistory, radio.ChooseOptions{
		AllowCurrent: m.CurrentStationID == "", RecentLimit: 3,
		Chooser: m.preferredStationChooser(), ExcludeIDs: excluded,
	})
}

func (m model) preferredStationChooser() radio.CandidateChooser {
	return func(candidates []radio.Station) (radio.Station, bool) {
		qualified := make(map[string]int)
		if m.ObservationHistory != nil {
			for _, listen := range m.ObservationHistory.RadioListens() {
				qualified[listen.StationID] = min(3, qualified[listen.StationID]+1)
			}
		}
		return weightedStation(candidates, qualified, m.Favorites, rand.IntN)
	}
}

func weightedStation(candidates []radio.Station, qualified map[string]int, favorites *radio.Favorites, draw func(int) int) (radio.Station, bool) {
	if len(candidates) == 0 {
		return radio.Station{}, false
	}
	weights := make([]int, len(candidates))
	total := 0
	for i, station := range candidates {
		weight := 10 + min(3, qualified[station.ID])
		if favorites.Contains(station.ID) {
			weight += 3
		}
		weights[i] = weight
		total += weight
	}
	ticket := draw(total)
	for i, weight := range weights {
		if ticket < weight {
			return candidates[i], true
		}
		ticket -= weight
	}
	return radio.Station{}, false
}

func appendPlaybackStatus(status, detail string) string {
	if status == "" {
		return detail
	}
	return status + " • " + detail
}

func (m model) pinnedIntents() []radio.Intent {
	if len(m.PinnedIntents.IDs()) == 0 {
		return nil
	}
	var intents []radio.Intent
	for _, preset := range radio.Presets {
		if intent := radio.VibeIntent(preset); m.PinnedIntents.Contains(pinID(intent)) {
			intents = append(intents, intent)
		}
	}
	for _, family := range radio.MoodFamilies {
		if intent := radio.MoodIntent(family); m.PinnedIntents.Contains(pinID(intent)) {
			intents = append(intents, intent)
		}
	}
	slices.SortStableFunc(intents, func(a, b radio.Intent) int {
		return strings.Compare(a.Name, b.Name)
	})
	return intents
}
