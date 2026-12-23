package main

import (
	"encoding/json"
	"errors"
	"fmt"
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
	return saveStateJSON(path, session)
}

func saveStateJSON(path string, value any) error {
	return writeStateJSON(path, value, true)
}

func writeStateJSON(path string, value any, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(value)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if replace {
		return os.Rename(file.Name(), path)
	}
	return os.Link(file.Name(), path)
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
	var reasons []string
	if found && !m.HiddenStations.Contains(preferredID) && intent.Criteria.Matches(*station) {
		reasons = append([]string{"Last confirmed station from the saved session."}, matchedCriteria(intent, *station)...)
	} else {
		choice, details, ok := m.chooseProgrammedStation(intent, m.automaticExclusions())
		if !ok {
			m.PlaybackStatus = "No available station fits " + intent.Name + "."
			return m
		}
		station, reasons = &choice, details
	}
	next, loaded := m.loadStation(*station)
	if loaded {
		next.StationReasons = reasons
		next.ActiveIntent = intent
		next = next.cancelActiveDJSet()
		next.DJSet = djSet{}
		next.VibePickerOpen = false
		next.MoodPickerOpen = false
		next.GenrePickerOpen = false
		next.PinnedPickerOpen = false
	}
	return next
}

func (m model) programmedStation() (radio.Station, []string, bool) {
	if m.PendingEntryID != 0 {
		return radio.Station{}, nil, false
	}
	excluded := m.automaticExclusions()
	if m.CurrentStationID != "" {
		excluded = append(excluded, m.CurrentStationID)
	}
	if m.DJSet.active() {
		return m.chooseSetStation(excluded)
	}
	return m.chooseProgrammedStation(m.ActiveIntent, excluded)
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
