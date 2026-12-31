package main

import (
	"fmt"
	"io"
	"reflect"
	"slices"
	"time"
)

func reviewDJScheduleOnce(args []string, in io.Reader, out io.Writer, now time.Time) error {
	if len(args) < 2 || len(args) > 3 {
		return fmt.Errorf("use dj schedule-once SET skip|RFC3339 [REPLACEMENT_SET]")
	}
	path, err := appConfigPath("dj-schedule.json")
	if err != nil {
		return err
	}
	rules, err := readDJSchedule()
	if err != nil {
		return err
	}
	index := -1
	var occurrence time.Time
	for i, rule := range rules {
		if rule.Set != args[0] || !rule.Once.IsZero() {
			continue
		}
		at, ok := nextDJOccurrence(rule, now)
		if ok && (index < 0 || at.Before(occurrence)) {
			index, occurrence = i, at
		}
	}
	if index < 0 {
		return fmt.Errorf("no upcoming recurring rule for that set")
	}
	next := slices.Clone(rules)
	rule := rules[index]
	next[index].Skipped = slices.Clone(rule.Skipped)
	next[index].Skipped = slices.DeleteFunc(next[index].Skipped, func(at time.Time) bool { return at.Before(now) })
	next[index].Skipped = append(next[index].Skipped, occurrence)
	fmt.Fprintf(out, "Skip %q on %s\n", rule.Set, occurrence.Format(time.RFC3339))
	if args[1] != "skip" {
		at, err := time.Parse(time.RFC3339, args[1])
		if err != nil || at.Before(now) || !at.Equal(at.Truncate(time.Minute)) {
			return fmt.Errorf("choose a future whole-minute RFC3339 time")
		}
		rule.Once = at
		rule.At = at.Local().Format("15:04")
		rule.Skipped = nil
		if len(args) == 3 {
			rule.Set = args[2]
		}
		dir, err := djSetFolder()
		if err != nil {
			return err
		}
		sets, err := readSavedDJSets(dir)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(sets, func(s savedDJSet) bool { return s.Name == rule.Set }) {
			return fmt.Errorf("replacement set not found")
		}
		fmt.Fprintf(out, "Schedule %q once on %s\n", rule.Set, at.Format(time.RFC3339))
		if others := overlappingDJWindows(next, sets, at.In(now.Location()), rule.Set, -1); len(others) > 0 {
			fmt.Fprintf(out, "  overlaps scheduled window for %q\n", others)
		}
		next = append(next, rule)
	} else if len(args) == 3 {
		return fmt.Errorf("skip does not take a replacement")
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		current, err := readDJSchedule()
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(rules, current) {
			return errStateChanged
		}
		return saveStateJSON(path, next)
	})
}
