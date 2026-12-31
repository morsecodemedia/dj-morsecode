package main

import (
	"slices"
	"strings"
	"time"
)

func scheduleSetDuration(sets []savedDJSet, name string) time.Duration {
	for _, set := range sets {
		if strings.EqualFold(set.Name, name) {
			if index := slices.Index(setDurations, set.Length); index >= 0 {
				return djSet{Duration: index, Custom: set.Custom}.length()
			}
		}
	}
	return 0
}

func overlappingDJWindows(rules []djScheduleRule, sets []savedDJSet, at time.Time, set string, exclude int) []string {
	end := at.Add(max(time.Nanosecond, scheduleSetDuration(sets, set)))
	var names []string
	for i, rule := range rules {
		if i == exclude {
			continue
		}
		duration := max(time.Nanosecond, scheduleSetDuration(sets, rule.Set))
		start, ok := nextDJOccurrence(rule, at.Add(-duration).Add(time.Nanosecond))
		if !ok || !start.Before(end) {
			continue
		}
		name := rule.Set
		if name == "" {
			name = rule.Profile
		}
		names = append(names, name)
	}
	return names
}

func missedScheduledStart(rules []djScheduleRule, last, now time.Time, busy bool) (djScheduleRule, time.Time, bool) {
	// Reopening a terminal has no prior tick. Sleep gaps are bounded to
	// today's recent schedule and never trigger an automatic catch-up.
	if last.IsZero() || last.After(now) {
		last = now
	}
	from := maxTime(last.Add(time.Nanosecond), now.Add(-24*time.Hour))
	if busy {
		from = minTime(from, now)
	}
	var missed djScheduleRule
	var when time.Time
	for _, rule := range rules {
		if !rule.AutoStart {
			continue
		}
		for cursor := from; ; {
			start, ok := nextDJOccurrence(rule, cursor)
			if !ok || start.After(now) || start.Equal(now) && !busy {
				break
			}
			if start.After(when) {
				missed, when = rule, start
			}
			cursor = start.Add(time.Nanosecond)
		}
	}
	return missed, when, !when.IsZero()
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
