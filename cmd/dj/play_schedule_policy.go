package main

import (
	"fmt"
	"time"
)

type scheduleTransitionPolicy struct {
	Overlap     string
	Unavailable string
	OfferResume bool
}

func readScheduleTransitionPolicy() (scheduleTransitionPolicy, error) {
	path, err := appConfigPath("play-schedule.json")
	if err != nil {
		return scheduleTransitionPolicy{}, err
	}
	policy, err := readOptionalJSON[scheduleTransitionPolicy](path)
	if err != nil {
		return scheduleTransitionPolicy{}, err
	}
	if policy.Overlap != "" && policy.Overlap != "latest" && policy.Overlap != "earliest" {
		return scheduleTransitionPolicy{}, fmt.Errorf("Play Schedule Overlap must be latest or earliest")
	}
	if policy.Unavailable != "" && policy.Unavailable != "wait" && policy.Unavailable != "continue" {
		return scheduleTransitionPolicy{}, fmt.Errorf("Play Schedule Unavailable must be wait or continue")
	}
	return policy, nil
}

func (p scheduleTransitionPolicy) preferStart(candidate, current time.Time) bool {
	if p.Overlap == "earliest" {
		return candidate.Before(current)
	}
	return candidate.After(current)
}

func (m model) skipPlayScheduleSlot(index int) model {
	if m.PlaySchedule.Skipped == nil {
		m.PlaySchedule.Skipped = make(map[int]bool)
	}
	m.PlaySchedule.Skipped[index] = true
	return m.updateScheduleResume()
}
