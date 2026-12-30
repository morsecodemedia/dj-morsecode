package main

import (
	"fmt"
	"io"
	"reflect"
	"strconv"
	"time"
)

const lyricCoverageRetentionFile = "radio-lyric-coverage-retention.json"

func lyricCoverageRetention() int {
	path, err := appConfigPath(lyricCoverageRetentionFile)
	if err == nil {
		days, e := readOptionalJSON[int](path)
		if e == nil && days >= 1 && days <= 30 {
			return days
		}
	}
	return 30
}

func manageLyricCoveragePrivacy(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("use dj lyric-coverage-prune FROM TO [STATION_ID] [--apply] or keep DAYS [--apply]")
	}
	apply := args[len(args)-1] == "--apply"
	if apply {
		args = args[:len(args)-1]
	}
	if len(args) == 0 {
		return fmt.Errorf("provide a range or keep DAYS")
	}
	path, err := appConfigPath(lyricCoverageFile)
	if err != nil {
		return err
	}
	before, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
	if err != nil {
		return err
	}
	from, to, station := "", "", ""
	days := 0
	if len(args) == 2 && args[0] == "keep" {
		days, err = strconv.Atoi(args[1])
		if err != nil || days < 1 || days > 30 {
			return fmt.Errorf("choose a retention window of 1–30 days")
		}
		to = time.Now().UTC().AddDate(0, 0, -days).Format(time.DateOnly)
	} else {
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("provide inclusive UTC dates and an optional station ID")
		}
		from, to = args[0], args[1]
		if _, err := time.Parse(time.DateOnly, from); err != nil {
			return err
		}
		if _, err := time.Parse(time.DateOnly, to); err != nil || to < from {
			return fmt.Errorf("provide a valid date range")
		}
		if len(args) == 3 {
			station = args[2]
		}
	}
	count := 0
	next := make(map[string]map[string]lyricCoverage, len(before))
	for day, rows := range before {
		retained := make(map[string]lyricCoverage)
		for id, value := range rows {
			if day >= from && day <= to && (station == "" || id == station) {
				count++
				continue
			}
			retained[id] = value
		}
		if len(retained) > 0 {
			next[day] = retained
		}
	}
	fmt.Fprintf(out, "%d station-day rows would be removed.\n", count)
	if days > 0 {
		fmt.Fprintf(out, "Retain %d UTC days going forward.\n", days)
	}
	if !apply {
		return nil
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(before, current) {
			return errStateChanged
		}
		if err := saveStateJSON(path, next); err != nil {
			return err
		}
		if days > 0 {
			config, err := appConfigPath(lyricCoverageRetentionFile)
			if err != nil {
				return err
			}
			if err := saveStateJSON(config, days); err != nil {
				return err
			}
		}
		reopened, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(next, reopened) {
			return fmt.Errorf("reopened coverage differs from reviewed rows")
		}
		_, err = fmt.Fprintln(out, "Verified lyric coverage after reopening.")
		return err
	})
}
