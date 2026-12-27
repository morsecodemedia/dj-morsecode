package main

import (
	"maps"
	"time"
)

const scheduleRunFile = "dj-schedule-runs.json"

func claimDJScheduleSlot(now time.Time) (bool, error) {
	path, err := appConfigPath(scheduleRunFile)
	if err != nil {
		return false, err
	}
	key := now.Local().Format("2006-01-02 15:04")
	claimed := false
	err = withStateLock(path, func() error {
		runs, err := readOptionalJSON[map[string]time.Time](path)
		if err != nil {
			return err
		}
		if _, exists := runs[key]; exists {
			return nil
		}
		if runs == nil {
			runs = make(map[string]time.Time)
		}
		cutoff := now.AddDate(0, 0, -7)
		maps.DeleteFunc(runs, func(_ string, ran time.Time) bool { return ran.Before(cutoff) })
		runs[key] = now.UTC()
		if err := saveStateJSON(path, runs); err != nil {
			return err
		}
		claimed = true
		return nil
	})
	return claimed, err
}

func (m model) startClaimedDJSchedule(now time.Time, start func(model) model) model {
	claimed, err := claimDJScheduleSlot(now)
	if err != nil {
		m.PlaybackStatus = "Could not claim scheduled playback: " + safeDiagnostic(err.Error())
		return m
	}
	if !claimed {
		return m
	}
	return start(m)
}
