package main

import (
	"fmt"
	"slices"
	"strings"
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
	Custom                [3]djSetStage
	Naming, Browsing      bool
	Name                  string
	Visits                []setVisit
	StageResults          [3]setStageResult
	Saved                 []savedDJSet
	SavedIndex            int
}

func (s djSet) active() bool { return !s.Started.IsZero() }

func (s djSet) target(phase int) int {
	if custom := s.Custom[phase]; custom.Minutes > 0 {
		return (custom.MinEnergy + custom.MaxEnergy) / 2
	}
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
	phase := min(max(0, m.DJSet.Phase), len(setStages)-1)
	intent, allowed := m.DJSet.stageIntent(phase)
	if !allowed {
		return radio.Station{}, nil, false
	}
	if m.DJSet.Custom[phase].Minutes > 0 {
		return m.chooseProgrammedStation(intent, exclusions)
	}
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
		candidate.StageResults = [3]setStageResult{}
		preview := m
		preview.DJSet, preview.FailedStationIDs = candidate, nil
		if candidate.Custom[0].QueueKind != "" {
			now := time.Now()
			preview.DJSet.Started, preview.DJSet.Open = now, false
			preview.ActiveIntent = candidate.Intent
			next, started := preview.startMixedStage(now)
			if !started {
				m.PlaybackStatus = next.PlaybackStatus
				return m
			}
			return next
		}
		station, reasons, ok := preview.chooseSetStation(preview.automaticExclusions())
		if showStation, title, remaining, found := preview.stageBroadcast(0, time.Now()); found {
			station, reasons, ok = showStation, []string{"Followed show · " + title}, true
			candidate.Custom[0].BroadcastSeconds = int((remaining + time.Second - 1) / time.Second)
			candidate.StageResults[0].FollowedShow = true
		}
		if !ok {
			m.PlaybackStatus = "No station fits this set."
			return m
		}
		next, started := m.loadStation(station)
		if !started && candidate.Custom[0].BroadcastSeconds > 0 {
			candidate.Custom[0].BroadcastSeconds = 0
			candidate.StageResults[0].FollowedShow = false
			candidate.StageResults[0].ShowUnavailable = true
			if fallback, fallbackReasons, eligible := preview.chooseSetStation(append(preview.automaticExclusions(), station.ID)); eligible {
				next, started = m.loadStation(fallback)
				reasons = fallbackReasons
			}
		}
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
	length := s.length()
	if elapsed >= length {
		if m.Player != nil {
			if err := m.Player.Stop(); err != nil {
				m.PlaybackStatus = safeDiagnostic(err.Error())
				return m, true
			}
		}
		m = m.clearLoadedPlayback().finishSetRecap(true, "").clearDJSetProgress()
		m.DJSet = djSet{}
		m.MixedStage = mixedSetStage{}
		m.ActiveIntent = radio.Intent{}
		m.LastPlayback = playbackSnapshot{IsIdle: true}
		m.PlaybackStatus = "DJ Set complete."
		return m, true
	}
	phase := s.phaseAt(elapsed)
	if phase != s.Phase && m.PendingEntryID == 0 && !m.LastPlayback.Paused {
		m.DJSet.Phase = phase
		if s.Custom[phase].QueueKind != "" {
			next, started := m.startMixedStage(now)
			if !started {
				if next.Player != nil {
					_ = next.Player.Stop()
				}
				next = next.clearLoadedPlayback()
			}
			return next, true
		}
		if station, title, remaining, found := m.stageBroadcast(phase, now); found {
			stageStarted := s.Started
			for i := range phase {
				stageStarted = stageStarted.Add(s.stageLength(i))
			}
			span := now.Sub(stageStarted) + remaining
			if span <= 2*time.Hour {
				if next, started := m.loadStation(station); started {
					next.MixedStage = mixedSetStage{}
					next.DJSet.Custom[phase].BroadcastSeconds = int((span + time.Second - 1) / time.Second)
					next.DJSet.StageResults[phase].FollowedShow = true
					next.StationReasons = []string{"Followed show · " + title}
					return next.saveDJSetProgress(now, true), true
				}
			}
		}
		if s.Custom[phase].ShowStation != "" {
			m.DJSet.StageResults[phase].ShowUnavailable = true
		}
		if next, switched := m.switchFromMixedStage(now); switched {
			return next, true
		}
		next := m.nextStation()
		if next.PendingEntryID != 0 {
			return next, true
		}
		if s.Custom[phase].Minutes > 0 {
			intent, allowed := s.stageIntent(phase)
			station, playing := m.CurrentStation()
			if allowed && playing && intent.Criteria.Matches(*station) {
				return m.recordSetVisit().saveDJSetProgress(now, true), false
			}
			if m.Player != nil {
				if err := m.Player.Stop(); err != nil {
					m.DJSet.Phase = s.Phase
					m.PlaybackStatus = safeDiagnostic(err.Error())
					return m, true
				}
			}
			m = m.clearLoadedPlayback().cancelDJSetFor("No eligible station was available for the next stage.")
			m.ActiveIntent = radio.Intent{}
			m.PlaybackStatus = "DJ Set ended because the next stage has no available station."
			return m, true
		}
		return next, false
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
	duration := s.length()
	rows := []string{fmt.Sprintf("%s • %s", preview.Intent.Name, duration)}
	var start time.Duration
	for i, label := range setStages {
		if preview.Custom[i].QueueKind != "" {
			label += " · " + m.previewMixedStage(preview.Custom[i])
		}
		end := start + preview.stageLength(i)
		intent, ok := preview.stageIntent(i)
		candidates := []radio.Station(nil)
		if ok {
			candidates = radio.Match(intent.Criteria)
			if preview.Custom[i].Minutes == 0 {
				criteria := intent.Criteria
				criteria.MinEnergy, criteria.MaxEnergy = preview.target(i), preview.target(i)
				if exact := radio.Match(criteria); len(exact) > 0 {
					candidates = exact
				}
			}
			candidates = slices.DeleteFunc(candidates, func(s radio.Station) bool { return m.HiddenStations.Contains(s.ID) })
		}
		list := make([]string, 0, min(3, len(candidates)))
		for _, candidate := range candidates[:min(3, len(candidates))] {
			list = append(list, candidate.Name)
		}
		energy := fmt.Sprintf("%d/5", preview.target(i))
		if stage := preview.Custom[i]; stage.Minutes > 0 {
			energy = fmt.Sprintf("%d–%d/5", stage.MinEnergy, stage.MaxEnergy)
		}
		row := fmt.Sprintf("%s  %s–%s  energy %s", label, start, end, energy)
		if len(list) > 0 {
			row += " · " + strings.Join(list, ", ")
		} else {
			row += " · no matching stations"
		}
		rows = append(rows, row)
		start = end
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderWrappedControls("DJ SET", rows, m.Width, "↑/↓ vibe • ←/→ duration • 1/2/3 energy • e edit stages • s name & save • b saved sets • r recaps • enter start • esc back")
}
