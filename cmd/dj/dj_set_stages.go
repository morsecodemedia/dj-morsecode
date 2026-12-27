package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type djSetStage struct {
	Minutes                int
	MinEnergy, MaxEnergy   int
	Collection             string
	BroadcastSeconds       int    `json:",omitempty"`
	ShowStation, ShowTitle string `json:",omitempty"`
	Queue, QueueKind       string `json:",omitempty"`
}

type djStageEditor struct {
	Open         bool
	Stage, Field int
	Collections  []stationCollection
}

func validSetStages(stages [3]djSetStage) bool {
	for _, stage := range stages {
		if stage == (djSetStage{}) {
			continue
		}
		if stage.QueueKind != "" && (stage.QueueKind != "queue" && stage.QueueKind != "smart" || !validQueueName(stage.Queue)) {
			return false
		}
		if (stage.ShowStation == "") != (stage.ShowTitle == "") || (stage.ShowStation != "" && stage.QueueKind != "") {
			return false
		}
		if stage.BroadcastSeconds < 0 || stage.BroadcastSeconds > 7200 || (stage.BroadcastSeconds > 0 && stage.ShowStation == "") {
			return false
		}
		if stage.Minutes < 1 || stage.Minutes > 120 || stage.MinEnergy < 1 || stage.MaxEnergy > 5 || stage.MinEnergy > stage.MaxEnergy {
			return false
		}
	}
	return true
}

func (s djSet) stageLength(i int) time.Duration {
	if n := s.Custom[i].BroadcastSeconds; n > 0 {
		return time.Duration(n) * time.Second
	}
	if n := s.Custom[i].Minutes; n > 0 {
		return time.Duration(n) * time.Minute
	}
	length := setDurations[s.Duration]
	return time.Duration(i+1)*length/3 - time.Duration(i)*length/3
}

func (s djSet) length() time.Duration {
	return s.stageLength(0) + s.stageLength(1) + s.stageLength(2)
}

func (s djSet) phaseAt(elapsed time.Duration) int {
	for i := 0; i < len(setStages)-1; i++ {
		if elapsed < s.stageLength(i) {
			return i
		}
		elapsed -= s.stageLength(i)
	}
	return len(setStages) - 1
}

func (s djSet) stageIntent(phase int) (radio.Intent, bool) {
	intent := s.Intent
	stage := s.Custom[phase]
	if stage.Minutes == 0 {
		return intent, true
	}
	intent.Criteria.MinEnergy, intent.Criteria.MaxEnergy = stage.MinEnergy, stage.MaxEnergy
	if stage.Collection != "" {
		dir, err := stationCollectionsDir()
		if err != nil {
			return intent, false
		}
		collections, err := readStationCollections(dir)
		if err != nil {
			return intent, false
		}
		pos := slices.IndexFunc(collections, func(c stationCollection) bool { return c.key() == stage.Collection })
		if pos < 0 || len(collections[pos].IDs) == 0 {
			return intent, false
		}
		intent.Criteria.StationIDs = collections[pos].IDs
	}
	return intent, true
}

func (m model) openDJStageEditor() model {
	if m.DJSet.active() {
		m.PlaybackStatus = "Finish the active set before editing stages."
		return m
	}
	dir, err := stationCollectionsDir()
	var collections []stationCollection
	if err == nil {
		collections, err = readStationCollections(dir)
	}
	m.DJStageEditor = djStageEditor{Open: true, Collections: collections}
	if err != nil {
		m.PlaybackStatus = err.Error()
	}
	return m
}

func (m model) updateDJStageEditor(key string) model {
	v := &m.DJStageEditor
	s := &m.DJSet
	switch key {
	case "esc", "enter":
		v.Open = false
	case "up", "k":
		v.Field = max(0, v.Field-1)
	case "down", "j":
		v.Field = min(3, v.Field+1)
	case "tab":
		v.Stage = (v.Stage + 1) % len(setStages)
	case "r":
		s.Custom[v.Stage] = djSetStage{}
	case "left", "right":
		stage := s.Custom[v.Stage]
		if stage.Minutes == 0 {
			stage = m.defaultSetStage(v.Stage)
		}
		delta := 1
		if key == "left" {
			delta = -1
		}
		switch v.Field {
		case 0:
			stage.Minutes = min(120, max(1, stage.Minutes+delta))
		case 1:
			stage.MinEnergy = min(stage.MaxEnergy, max(1, stage.MinEnergy+delta))
		case 2:
			stage.MaxEnergy = min(5, max(stage.MinEnergy, stage.MaxEnergy+delta))
		case 3:
			index := slices.IndexFunc(v.Collections, func(c stationCollection) bool { return c.key() == stage.Collection })
			index = min(len(v.Collections)-1, max(-1, index+delta))
			stage.Collection = ""
			if index >= 0 {
				stage.Collection = v.Collections[index].key()
			}
		}
		s.Custom[v.Stage] = stage
	}
	return m
}

func (m model) defaultSetStage(i int) djSetStage {
	s := m.DJSet
	s.Intent = radio.VibeIntent(radio.Presets[s.Vibe])
	target := s.target(i)
	return djSetStage{Minutes: int(s.stageLength(i).Minutes()), MinEnergy: target, MaxEnergy: target}
}

func (m model) renderDJStageEditor() string {
	v := m.DJStageEditor
	stage := m.DJSet.Custom[v.Stage]
	if stage.Minutes == 0 {
		stage = m.defaultSetStage(v.Stage)
	}
	collection := "Any matching station"
	if stage.Collection != "" {
		collection = "Unavailable collection"
		for _, item := range v.Collections {
			if item.key() == stage.Collection {
				collection = item.Name
				break
			}
		}
	}
	rows := []string{fmt.Sprintf("Duration  %d minutes", stage.Minutes), fmt.Sprintf("Minimum energy  %d", stage.MinEnergy), fmt.Sprintf("Maximum energy  %d", stage.MaxEnergy), "Station collection  " + collection}
	rows[v.Field] = "▶ " + rows[v.Field]
	return ui.RenderWrappedControls("EDIT DJ SET · "+strings.ToUpper(setStages[v.Stage]), rows, m.Width, "tab stage • ↑/↓ field • ←/→ change • r reset stage • enter preview")
}

func (m model) activeStationCriteria() radio.Criteria {
	if m.DJSet.active() {
		if intent, ok := m.DJSet.stageIntent(m.DJSet.Phase); ok {
			return intent.Criteria
		}
		return radio.Criteria{StationIDs: []string{}}
	}
	return m.ActiveIntent.Criteria
}
