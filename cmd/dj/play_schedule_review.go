package main

import (
	"fmt"
	"maps"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type scheduleLineupReview struct {
	Plan   playScheduleState
	Index  int
	Status string
	Active bool
	Before map[int]bool
}

func (m model) startPlaySchedule(now time.Time) model {
	plan, err := m.preparePlaySchedule(now)
	if err != nil {
		m.ShowCalendar.Status = err.Error()
		return m
	}
	return m.activatePlaySchedule(plan)
}

func (m model) activatePlaySchedule(plan playScheduleState) model {
	if enabled := len(plan.Slots) - len(plan.Skipped); enabled > 0 {
		plan.Enabled = true
		m.PlaySchedule = plan
		m.ShowCalendar.Status = fmt.Sprintf("Play Schedule active for %d slots today.", enabled)
		m = m.updateScheduleResume()
	}
	return m
}

func (m model) openScheduleLineup(now time.Time) model {
	plan := m.PlaySchedule
	if m.ShowCalendar.Agenda != nil && plan.Enabled {
		plan.Slots = slices.Clone(plan.Slots)
		plan.Skipped = maps.Clone(plan.Skipped)
	} else {
		var err error
		plan, err = m.preparePlaySchedule(now)
		if err != nil {
			m.ShowCalendar.Status = err.Error()
			return m
		}
	}
	if plan.Skipped == nil {
		plan.Skipped = make(map[int]bool)
	}
	review := &scheduleLineupReview{Plan: plan}
	if m.ShowCalendar.Agenda != nil && plan.Enabled {
		review.Active, review.Before = true, maps.Clone(plan.Skipped)
	}
	if v := m.ShowCalendar.Agenda; v != nil {
		id := v.selected().ID
		if id != "" {
			if i := slices.IndexFunc(plan.Slots, func(slot scheduledListen) bool { return slot.AiringID == id }); i >= 0 {
				review.Index = i
			}
		}
	}
	m.ShowCalendar.Lineup = review
	return m
}

func (m model) updateScheduleLineup(key string, now time.Time) (tea.Model, tea.Cmd) {
	review := m.ShowCalendar.Lineup
	switch key {
	case "esc":
		m.ShowCalendar.Lineup = nil
	case "up", "k":
		review.Index = max(0, review.Index-1)
	case "down", "j":
		review.Index = min(len(review.Plan.Slots)-1, review.Index+1)
	case " ":
		if review.Plan.Skipped[review.Index] {
			delete(review.Plan.Skipped, review.Index)
		} else {
			review.Plan.Skipped[review.Index] = true
		}
		review.Status = ""
	case "enter":
		for i, slot := range review.Plan.Slots {
			if !slot.End.After(now) || !slot.Start.Before(review.Plan.Until) ||
				slot.Set != nil && now.Sub(slot.Start) >= time.Minute {
				review.Plan.Skipped[i] = true
			}
		}
		if len(review.Plan.Slots) == len(review.Plan.Skipped) {
			review.Status = "Include at least one upcoming or active slot."
			return m, nil
		}
		if review.Active {
			current := m.PlaySchedule
			sameSlot := func(a, b scheduledListen) bool {
				return scheduleResumeKey(a) == scheduleResumeKey(b) && a.Start.Equal(b.Start) && a.End.Equal(b.End)
			}
			if !current.Enabled || !current.Until.Equal(review.Plan.Until) ||
				!maps.Equal(current.Skipped, review.Before) || !slices.EqualFunc(current.Slots, review.Plan.Slots, sameSlot) {
				review.Status = "The lineup changed while open. Close and reopen it to review the latest slots."
				return m, nil
			}
			m.PlaySchedule.Skipped = review.Plan.Skipped
			m.ShowCalendar.Lineup = nil
			m.ShowCalendar.Status = "Play Schedule lineup updated."
			return m.updateScheduleResume(), nil
		}
		m = m.finishBlindStation()
		m = m.activatePlaySchedule(review.Plan)
		m.ShowCalendar.Lineup = nil
	}
	return m, nil
}

func (m model) renderScheduleLineup() string {
	review := m.ShowCalendar.Lineup
	const footer = "↑↓ slot • space include/exclude • enter play selected • esc"
	rows := []string{}
	if review.Status != "" {
		rows = append(rows, review.Status)
	}
	count := m.visibleListRows(footer, len(rows))
	first := min(max(0, review.Index-count/2), max(0, len(review.Plan.Slots)-count))
	for i, slot := range review.Plan.Slots[first:min(first+count, len(review.Plan.Slots))] {
		index := i + first
		marker := "[x]"
		if review.Plan.Skipped[index] {
			marker = "[ ]"
		}
		focus := " "
		if index == review.Index {
			focus = "▶"
		}
		rows = append(rows, fmt.Sprintf("%s %s %s–%s · %s", focus, marker,
			slot.Start.Local().Format("15:04"), slot.End.Local().Format("15:04"), scheduleSlotLabel(slot)))
	}
	return ui.RenderWrappedControls("PLAY SCHEDULE LINEUP", rows, m.Width, footer)
}

func scheduleSlotLabel(slot scheduledListen) string {
	switch {
	case slot.Blind != nil:
		return "Blind Block"
	case slot.Set != nil:
		return fmt.Sprintf("DJ Set %q", slot.Title)
	default:
		return fmt.Sprintf("%q · %s", slot.Title, slot.StationID)
	}
}

func nextScheduleSwitch(state playScheduleState, now time.Time) (time.Time, int, bool) {
	// Simulate only actual window boundaries. A scheduled start occurring
	// entirely inside a higher-priority window must not be advertised.
	var times []time.Time
	for i, slot := range state.Slots {
		if state.Skipped[i] {
			continue
		}
		for _, at := range []time.Time{slot.Start, slot.End} {
			if at.After(now) && at.Before(state.Until) {
				times = append(times, at)
			}
		}
	}
	slices.SortFunc(times, time.Time.Compare)
	current := selectScheduleSlot(state.Slots, state.Skipped, state.Current, now, state.Policy)
	for _, at := range times {
		next := selectScheduleSlot(state.Slots, state.Skipped, current, at, state.Policy)
		if next != current {
			return at, next, true
		}
	}
	if state.Until.After(now) {
		return state.Until, -1, true
	}
	return time.Time{}, -1, false
}
