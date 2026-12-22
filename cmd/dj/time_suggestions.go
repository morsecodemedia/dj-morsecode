package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func (m model) startExplicitIntent(intent radio.Intent) model {
	next := m.startIntent(intent, "")
	if next.ObservationHistory == nil || (intent.Type != radio.IntentVibe && intent.Type != radio.IntentMood) ||
		next.PendingEntryID == 0 || next.PendingEntryID == m.PendingEntryID {
		return next
	}
	now := time.Now()
	err := next.ObservationHistory.RecordIntentChoice(observation.IntentChoice{
		Kind: string(intent.Type), ID: intent.ID, ChosenAt: now, LocalHour: now.Local().Hour(),
	})
	if err != nil {
		next.PlaybackStatus = appendPlaybackStatus(next.PlaybackStatus, err.Error())
	}
	return next
}

func (m model) suggestedIntent(now time.Time) radio.Intent {
	if m.ObservationHistory == nil {
		return radio.Intent{}
	}
	type tally struct {
		days map[string]bool
		last time.Time
	}
	choices := make(map[[2]string]tally)
	period := now.Local().Hour() / 6
	cutoff := now.AddDate(0, 0, -90)
	for _, choice := range m.ObservationHistory.IntentChoices() {
		if choice.ChosenAt.Before(cutoff) || choice.ChosenAt.After(now) || choice.LocalHour/6 != period {
			continue
		}
		key := [2]string{choice.Kind, choice.ID}
		value := choices[key]
		if value.days == nil {
			value.days = make(map[string]bool)
		}
		value.days[choice.ChosenAt.Format(time.DateOnly)] = true
		if choice.ChosenAt.After(value.last) {
			value.last = choice.ChosenAt
		}
		choices[key] = value
	}
	var best radio.Intent
	var bestValue tally
	consider := func(intent radio.Intent) {
		value := choices[[2]string{string(intent.Type), intent.ID}]
		if count, bestCount := len(value.days), len(bestValue.days); count < 2 || count < bestCount ||
			(count == bestCount && !value.last.After(bestValue.last)) {
			return
		}
		for _, station := range radio.Match(intent.Criteria) {
			if !m.HiddenStations.Contains(station.ID) {
				best, bestValue = intent, value
				return
			}
		}
	}
	for _, preset := range radio.Presets {
		consider(radio.VibeIntent(preset))
	}
	for _, family := range radio.MoodFamilies {
		consider(radio.MoodIntent(family))
	}
	return best
}
