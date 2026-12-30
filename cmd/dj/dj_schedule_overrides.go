package main

import (
	"fmt"
	"io"
	"reflect"
	"slices"
	"time"
)

type djScheduleOverride struct {
	At        time.Time
	Label     string
	RuleIndex int
	IsSkip    bool
}

func upcomingDJOverrides(rules []djScheduleRule, now time.Time) []djScheduleOverride {
	var overrides []djScheduleOverride
	for i, rule := range rules {
		label := rule.Set
		if label == "" {
			label = rule.Profile
		}
		if !rule.Once.IsZero() && !rule.Once.Before(now) {
			overrides = append(overrides, djScheduleOverride{rule.Once, label, i, false})
		}
		for _, skip := range rule.Skipped {
			if !skip.Before(now) {
				overrides = append(overrides, djScheduleOverride{skip, label, i, true})
			}
		}
	}
	slices.SortStableFunc(overrides, func(a, b djScheduleOverride) int { return a.At.Compare(b.At) })
	return overrides
}

func conflictingDJScheduleStarts(rules []djScheduleRule, at time.Time, ruleIndex int) []string {
	var names []string
	for i, other := range rules {
		if i == ruleIndex {
			continue
		}
		if start, ok := nextDJOccurrence(other, at); ok && start.Equal(at) {
			name := other.Set
			if name == "" {
				name = other.Profile
			}
			names = append(names, name)
		}
	}
	return names
}

func manageDJScheduleOverrides(args []string, in io.Reader, out io.Writer, now time.Time) error {
	rules, err := readDJSchedule()
	if err != nil {
		return err
	}
	overrides := upcomingDJOverrides(rules, now)
	if len(args) == 1 && args[0] == "list" {
		for _, entry := range overrides {
			kind := "once"
			if entry.IsSkip {
				kind = "skip"
			}
			fmt.Fprintf(out, "%s · %s · %q\n", entry.At.Format(time.RFC3339), kind, entry.Label)
			if !entry.IsSkip {
				if others := conflictingDJScheduleStarts(rules, entry.At.In(now.Location()), entry.RuleIndex); len(others) > 0 {
					fmt.Fprintf(out, "  overlaps scheduled start of %q\n", others)
				}
			}
		}
		if len(overrides) == 0 {
			fmt.Fprintln(out, "No upcoming schedule overrides.")
		}
		return nil
	}
	if len(args) != 4 || args[0] != "undo" || (args[1] != "skip" && args[1] != "once") {
		return fmt.Errorf("use schedule-overrides list or schedule-overrides undo skip|once NAME RFC3339")
	}
	at, err := time.Parse(time.RFC3339, args[3])
	if err != nil {
		return fmt.Errorf("choose an override time in RFC3339 format")
	}
	match := func(entry djScheduleOverride) bool {
		return entry.IsSkip == (args[1] == "skip") && entry.At.Equal(at) && entry.Label == args[2]
	}
	matches := slices.DeleteFunc(overrides, func(e djScheduleOverride) bool { return !match(e) })
	if len(matches) != 1 {
		return fmt.Errorf("expected one matching upcoming override; review schedule-overrides list")
	}
	entry := matches[0]
	next := slices.Clone(rules)
	if entry.IsSkip {
		rule := &next[entry.RuleIndex]
		rule.Skipped = slices.DeleteFunc(slices.Clone(rule.Skipped), func(t time.Time) bool { return t.Equal(at) })
		fmt.Fprintf(out, "Restore the recurring start of %q on %s?\n", entry.Label, at.Format(time.RFC3339))
		if others := conflictingDJScheduleStarts(next, at.In(now.Location()), entry.RuleIndex); len(others) > 0 {
			fmt.Fprintf(out, "  overlaps scheduled start of %q\n", others)
		}
	} else {
		next = slices.Delete(next, entry.RuleIndex, entry.RuleIndex+1)
		fmt.Fprintf(out, "Cancel the one-time start of %q on %s?\n", entry.Label, at.Format(time.RFC3339))
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	path, err := appConfigPath("dj-schedule.json")
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readDJSchedule()
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(latest, rules) {
			return errStateChanged
		}
		if entry.At.Before(time.Now()) {
			return fmt.Errorf("the override time passed during review")
		}
		return saveStateJSON(path, next)
	})
}
