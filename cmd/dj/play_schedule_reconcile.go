package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

func reconcilePlaySchedule(state playScheduleState, refreshed []showAiring, now time.Time) (playScheduleState, string) {
	if !state.Enabled {
		return state, ""
	}
	var summary []string
	for i, slot := range state.Slots {
		if slot.StationID == "" || state.Skipped[i] || !slot.End.After(now) {
			continue
		}
		var candidates []radioProgram
		for _, airing := range refreshed {
			program := airing.Program
			if airing.Cached || airing.Show.StationID != slot.StationID {
				continue
			}
			if id := icalUID(airing.Show, program); slot.AiringID != "" && slot.AiringID == id {
				candidates = []radioProgram{program}
				break
			}
			if !sameScheduledShow(slot, program) ||
				program.Start.In(now.Location()).Format(time.DateOnly) != slot.Start.In(now.Location()).Format(time.DateOnly) {
				continue
			}
			if program.Start.Equal(slot.Start) {
				candidates = []radioProgram{program}
				break
			}
			if !slices.ContainsFunc(candidates, func(p radioProgram) bool { return p.Start.Equal(program.Start) }) {
				candidates = append(candidates, program)
			}
		}
		if len(candidates) != 1 {
			// Missing or ambiguous listings may reflect partial publisher data.
			continue
		}
		next := candidates[0]
		if next.Cancelled || !next.Start.Before(state.Until) {
			if state.Skipped == nil {
				state.Skipped = make(map[int]bool)
			}
			state.Skipped[i] = true
			summary = append(summary, fmt.Sprintf("%q removed from lineup", slot.Title))
		} else if !next.Start.Equal(slot.Start) || !next.End.Equal(slot.End) {
			state.Slots[i].Start, state.Slots[i].End = next.Start, next.End
			summary = append(summary, fmt.Sprintf("%q updated to %s–%s", slot.Title, next.Start.Local().Format("15:04"), next.End.Local().Format("15:04")))
		}
	}
	if len(summary) > 0 {
		summary = append(summary, describeScheduleHandoff(state, now))
	}
	return state, strings.Join(summary, " · ")
}

func sameScheduledShow(slot scheduledListen, program radioProgram) bool {
	if slot.ShowID != "" && program.ShowID != "" {
		return slot.ShowID == program.ShowID
	}
	return strings.EqualFold(strings.TrimSpace(slot.Title), strings.TrimSpace(program.Title))
}

func describeScheduleHandoff(state playScheduleState, now time.Time) string {
	if state.Paused {
		return "Play Schedule is paused"
	}
	current := selectScheduleSlot(state.Slots, state.Skipped, state.Current, now, state.Policy)
	if current >= 0 && current != state.Current {
		return fmt.Sprintf("Next handoff is to %s now", scheduleSlotLabel(state.Slots[current]))
	}
	if at, next, ok := nextScheduleSwitch(state, now); ok && next >= 0 {
		return fmt.Sprintf("Next handoff to %s at %s", scheduleSlotLabel(state.Slots[next]), at.In(now.Location()).Format("15:04"))
	}
	return "No later handoff on today's lineup"
}
