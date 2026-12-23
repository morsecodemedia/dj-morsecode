package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

var setDurations = []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour}
var setStages = []string{"Warm up", "Peak", "Cool down"}

type djSet struct {
	Open                  bool
	Vibe, Duration, Phase int
	Intent                radio.Intent
	Started               time.Time
	Stages                [3]int
	Naming, Browsing      bool
	Name                  string
	Visits                []setVisit
	Saved                 []savedDJSet
	SavedIndex            int
}

func (s djSet) active() bool { return !s.Started.IsZero() }

func (s djSet) target(phase int) int {
	if s.Stages[phase] > 0 {
		return s.Stages[phase]
	}
	lo, hi := max(1, s.Intent.Criteria.MinEnergy), s.Intent.Criteria.MaxEnergy
	if hi == 0 {
		hi = 5
	}
	if phase == 1 {
		return hi
	}
	return lo
}

func (m model) chooseSetStation(exclusions []string) (radio.Station, []string, bool) {
	intent := m.DJSet.Intent
	phase := min(max(0, m.DJSet.Phase), len(setStages)-1)
	target := m.DJSet.target(phase)
	constrained := intent
	constrained.Criteria.MinEnergy, constrained.Criteria.MaxEnergy = target, target
	station, reasons, ok := m.chooseProgrammedStation(constrained, exclusions)
	if !ok {
		station, reasons, ok = m.chooseProgrammedStation(intent, exclusions)
		if ok {
			reasons = append(reasons, "No eligible station at the target energy. Kept the set’s vibe.")
		}
	}
	if ok {
		reasons = append([]string{fmt.Sprintf("DJ Set • %s • target energy %d/5", setStages[phase], target)}, reasons...)
	}
	return station, reasons, ok
}

func (m model) updateDJSetKey(key string) model {
	set := &m.DJSet
	switch key {
	case "esc":
		set.Open = false
	case "up", "k":
		next := max(0, set.Vibe-1)
		if next != set.Vibe {
			set.Stages = [3]int{}
		}
		set.Vibe = next
	case "down", "j":
		next := min(set.Vibe+1, len(radio.Presets)-1)
		if next != set.Vibe {
			set.Stages = [3]int{}
		}
		set.Vibe = next
	case "left", "h":
		set.Duration = max(0, set.Duration-1)
	case "right", "l":
		set.Duration = min(set.Duration+1, len(setDurations)-1)
	case "enter":
		candidate := *set
		candidate.Intent = radio.VibeIntent(radio.Presets[set.Vibe])
		candidate.Started, candidate.Visits, candidate.Phase = time.Time{}, nil, 0
		preview := m
		preview.DJSet, preview.FailedStationIDs = candidate, nil
		station, reasons, ok := preview.chooseSetStation(preview.automaticExclusions())
		if !ok {
			m.PlaybackStatus = "No station fits this set."
			return m
		}
		next, started := m.loadStation(station)
		if started {
			next = next.cancelActiveDJSet()
			next.ActiveIntent = candidate.Intent
			candidate.Open, candidate.Started = false, time.Now()
			next.DJSet = candidate
			next.FailedStationIDs = nil
			next.StationReasons = reasons
			next = next.saveDJSetProgress(candidate.Started, true)
		}
		m = next
	}
	return m
}

func (m model) advanceDJSet(now time.Time) (model, bool) {
	s := m.DJSet
	if !s.active() {
		return m, false
	}
	if m.ActiveIntent.ID != s.Intent.ID || !m.ActiveIntent.Active() {
		return m.cancelActiveDJSet(), false
	}
	elapsed := max(0, now.Sub(s.Started))
	length := setDurations[s.Duration]
	if elapsed >= length {
		if m.Player != nil {
			if err := m.Player.Stop(); err != nil {
				m.PlaybackStatus = safeDiagnostic(err.Error())
				return m, true
			}
		}
		m = m.clearLoadedPlayback().finishSetRecap(true).clearDJSetProgress()
		m.DJSet = djSet{}
		m.ActiveIntent = radio.Intent{}
		m.LastPlayback = playbackSnapshot{IsIdle: true}
		m.PlaybackStatus = "DJ Set complete."
		return m, true
	}
	phase := int(elapsed / (length / 3))
	if phase != s.Phase && m.PendingEntryID == 0 && !m.LastPlayback.Paused {
		m.DJSet.Phase = phase
		next := m.nextStation()
		return next, next.PendingEntryID != 0
	}
	return m, false
}

func (m model) renderDJSet() string {
	s := m.DJSet
	if s.Naming {
		rows := []string{"Set name  " + s.Name + "▏"}
		if m.PlaybackStatus != "" {
			rows = append(rows, m.PlaybackStatus)
		}
		return ui.RenderWrappedControls("SAVE DJ SET", rows, m.Width, "enter save • ctrl+u clear • esc cancel")
	}
	if s.Browsing {
		return m.renderSavedDJSets()
	}
	preview := s
	preview.Intent = radio.VibeIntent(radio.Presets[s.Vibe])
	duration := setDurations[s.Duration]
	rows := []string{fmt.Sprintf("%s • %s", preview.Intent.Name, duration)}
	for i, label := range setStages {
		rows = append(rows, fmt.Sprintf("%s  %s–%s  energy %d/5", label, time.Duration(i)*duration/3, time.Duration(i+1)*duration/3, preview.target(i)))
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderWrappedControls("DJ SET", rows, m.Width, "↑/↓ vibe • ←/→ duration • 1/2/3 energy • s name & save • b saved sets • r recaps • enter start • esc back")
}
