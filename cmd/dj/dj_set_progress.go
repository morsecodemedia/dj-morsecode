package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const djSetCheckpointInterval = 10 * time.Second

type djSetProgress struct {
	VibeID, Name, StationID string
	Duration, Elapsed       time.Duration
	Phase                   int
	Stages                  [3]int
	Custom                  [3]djSetStage `json:",omitzero"`
	Visits                  []setVisit
	StageResults            [3]setStageResult `json:",omitzero"`
	Mixed                   mixedSetStage     `json:",omitzero"`
}

func (p djSetProgress) valid() bool {
	_, found := radio.FindPreset(p.VibeID)
	return found && slices.Contains(setDurations, p.Duration) &&
		validSetStages(p.Custom) && p.Elapsed >= 0 && p.Elapsed < p.length() && p.Phase >= 0 && p.Phase < len(setStages) &&
		!slices.ContainsFunc(p.Stages[:], func(level int) bool { return level < 1 || level > 5 })
}

func (p djSetProgress) length() time.Duration {
	index := slices.Index(setDurations, p.Duration)
	if index < 0 {
		return 0
	}
	return (djSet{Duration: index, Custom: p.Custom}).length()
}

func openDJSetProgress() (string, djSetProgress, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", djSetProgress{}, err
	}
	path := filepath.Join(dir, "dj-morsecode", "active-dj-set.json")
	state, err := readDJSetProgress(path)
	return path, state, err
}

func readDJSetProgress(path string) (djSetProgress, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return djSetProgress{}, nil
	}
	if err != nil {
		return djSetProgress{}, err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 4<<20)
	if err != nil {
		return djSetProgress{}, err
	}
	var state djSetProgress
	if json.Unmarshal(data, &state) != nil || !state.valid() {
		return djSetProgress{}, fmt.Errorf("invalid saved DJ Set progress")
	}
	return state, nil
}

func (m model) saveDJSetProgress(now time.Time, force bool) model {
	set := m.DJSet
	if !set.active() {
		return m
	}
	if m.ActiveIntent.ID != set.Intent.ID || !m.ActiveIntent.Active() {
		return m.clearDJSetProgress()
	}
	if !force && now.Sub(m.DJSetSavedAt) < djSetCheckpointInterval {
		return m
	}
	progress := m.currentDJSetProgress(now)
	if !progress.valid() {
		return m.clearDJSetProgress()
	}
	m.DJSetSavedAt = now
	if m.DJSetProgressPath != "" {
		if err := m.persistDJSetProgress(progress); err != nil {
			m.PlaybackStatus = "Save DJ Set progress: " + err.Error()
			return m
		}
	}
	m.SavedDJSetProgress = progress
	return m
}

func (m model) currentDJSetProgress(now time.Time) djSetProgress {
	set := m.DJSet
	duration := setDurations[set.Duration]
	elapsed := max(0, now.Sub(set.Started))

	id := m.CurrentStationID
	if id == "" {
		id = m.PendingStationID
	}
	if id == "" {
		id = m.SavedDJSetProgress.StationID
	}
	progress := djSetProgress{VibeID: set.Intent.ID, Name: set.Name, StationID: id, Duration: duration, Elapsed: elapsed, Phase: set.Phase, Visits: slices.Clone(set.Visits), Custom: set.Custom, StageResults: set.StageResults}
	progress.Mixed = m.MixedStage
	progress.Mixed.Remaining = slices.Clone(m.MixedStage.Remaining)
	if progress.Mixed.Active && m.LastPlayback.Valid && m.LastPlayback.RootID == m.PlayingEntryID && m.PlayingEntryID != 0 {
		progress.Mixed.Position = m.LastPlayback.Position
	}
	for i := range progress.Stages {
		progress.Stages[i] = set.target(i)
	}
	return progress
}

func (m model) persistDJSetProgress(next djSetProgress) error {
	path := m.DJSetProgressPath
	return withStateLock(path, func() error {
		current, err := readDJSetProgress(path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, m.SavedDJSetProgress) {
			return errStateChanged
		}
		if !next.valid() {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}
		return saveStateJSON(path, next)
	})
}

func (m model) clearDJSetProgress() model {
	if m.DJSetProgressPath != "" && m.SavedDJSetProgress.valid() {
		if err := m.persistDJSetProgress(djSetProgress{}); err != nil {
			m.PlaybackStatus = "Clear DJ Set progress: " + err.Error()
		}
	}
	m.SavedDJSetProgress = djSetProgress{}
	m.DJSetSavedAt = time.Time{}
	return m
}

func (m model) cancelActiveDJSet() model {
	return m.cancelDJSetFor("Another playback source replaced the set.")
}

func (m model) cancelDJSetFor(reason string) model {
	if m.DJSet.active() {
		m = m.finishSetRecap(false, reason).clearDJSetProgress()
		m.MixedStage = mixedSetStage{}
		m.DJSet = djSet{}
	}
	return m
}

func (m model) resumeDJSet(now time.Time) model {
	return m.resumeDJSetProgress(now, m.SavedDJSetProgress)
}

func (m model) resumeDJSetProgress(now time.Time, saved djSetProgress) model {
	m = m.leaveCommandMode()
	if !saved.valid() {
		return m
	}
	vibe := slices.IndexFunc(radio.Presets, func(p radio.Preset) bool { return p.ID == saved.VibeID })
	set := djSet{Vibe: vibe, Duration: slices.Index(setDurations, saved.Duration), Phase: saved.Phase,
		Stages: saved.Stages, Custom: saved.Custom, Visits: saved.Visits, StageResults: saved.StageResults, Name: saved.Name, Intent: radio.VibeIntent(radio.Presets[vibe])}
	if saved.Custom != ([3]djSetStage{}) {
		set.Phase = set.phaseAt(saved.Elapsed)
	}
	m.DJSet = set
	m.FailedStationIDs = nil
	if set.Custom[set.Phase].QueueKind != "" {
		next, _ := m.resumeMixedStage(set, saved, now)
		return next
	}
	preferred, ok := radio.Find(saved.StationID)
	var outcomes []observation.StationObservation
	if m.ObservationHistory != nil {
		outcomes = m.ObservationHistory.StationOutcomes()
	}
	cooledDown := !slices.ContainsFunc(radio.StationHealthWarnings(outcomes), func(warning radio.StationHealthWarning) bool {
		return warning.StationID == saved.StationID && warning.CoolingDown(now)
	})
	var station radio.Station
	var reasons []string
	stage, stageAvailable := set.stageIntent(set.Phase)
	if ok && stageAvailable && cooledDown && !m.HiddenStations.Contains(preferred.ID) && stage.Criteria.Matches(*preferred) {
		station = *preferred
		reasons = []string{"Resumed the station from this DJ Set."}
	} else {
		station, reasons, ok = m.chooseSetStation(m.automaticExclusions())
		if !ok {
			m.PlaybackStatus = "No station fits the saved DJ Set."
			return m
		}
	}
	next, started := m.loadStation(station)
	if !started {
		return next
	}
	next.ActiveIntent, next.StationReasons = set.Intent, reasons
	next.DJSet.Started = now.Add(-saved.Elapsed)
	return next.saveDJSetProgress(now, true)
}
