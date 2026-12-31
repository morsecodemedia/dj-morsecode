package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"
)

const playScheduleResumeFile = "play-schedule-resume.json"

type scheduleResumeState struct {
	Until    time.Time
	Selected []string
}

func scheduleResumeKey(slot scheduledListen) string {
	if slot.AiringID != "" {
		return slot.AiringID
	}
	return legacyScheduleResumeKey(slot)
}

func legacyScheduleResumeKey(slot scheduledListen) string {
	kind := "radio"
	var block []byte
	switch {
	case slot.Set != nil:
		kind = "set"
	case slot.Blind != nil:
		kind = "blind"
		block, _ = json.Marshal(slot.Blind)
	}
	digest := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%s\x00%s\x00%s\x00%s", kind, slot.StationID, slot.Title,
		slot.Start.UTC().Format(time.RFC3339Nano), slot.End.UTC().Format(time.RFC3339Nano), block))
	return fmt.Sprintf("%x", digest)
}

func (m model) updateScheduleResume() model {
	if !m.PlaySchedule.Policy.OfferResume {
		return m
	}
	path, err := appConfigPath(playScheduleResumeFile)
	if err != nil {
		m.ShowCalendar.Status = "Could not locate Play Schedule resume state."
		return m
	}
	err = withStateLock(path, func() error {
		if !m.PlaySchedule.Enabled {
			err := os.Remove(path)
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		saved := scheduleResumeState{Until: m.PlaySchedule.Until}
		for i, slot := range m.PlaySchedule.Slots {
			if !m.PlaySchedule.Skipped[i] {
				saved.Selected = append(saved.Selected, scheduleResumeKey(slot))
			}
		}
		return saveStateJSON(path, saved)
	})
	if err != nil {
		m.ShowCalendar.Status = "Could not update Play Schedule resume state."
	}
	return m
}

func (m model) reopenScheduleFromCheckpoint(now time.Time) model {
	path, err := appConfigPath(playScheduleResumeFile)
	if err != nil {
		m.ShowCalendar.Status = "Could not locate Play Schedule resume state."
		return m
	}
	saved, err := readOptionalJSON[scheduleResumeState](path)
	if err != nil || !saved.Until.After(now) || len(saved.Selected) == 0 {
		m.ShowCalendar.Status = "No saved Play Schedule lineup remains today."
		return m
	}
	plan, err := m.preparePlaySchedule(now)
	if err != nil {
		m.ShowCalendar.Status = err.Error()
		return m
	}
	if !plan.Policy.OfferResume || !saved.Until.Equal(plan.Until) {
		m.ShowCalendar.Status = "Resume is disabled or the saved lineup has expired."
		return m
	}
	plan.Skipped = make(map[int]bool)
	included := 0
	for i, slot := range plan.Slots {
		if slices.Contains(saved.Selected, scheduleResumeKey(slot)) || slices.Contains(saved.Selected, legacyScheduleResumeKey(slot)) {
			included++
		} else {
			plan.Skipped[i] = true
		}
	}
	if included == 0 {
		m.ShowCalendar.Status = "No saved slots match the latest calendar. Open Lineup to choose again."
		return m
	}
	m.ShowCalendar.Lineup = &scheduleLineupReview{Plan: plan, Status: "Review the saved selections and any changed airings before resuming."}
	return m
}
