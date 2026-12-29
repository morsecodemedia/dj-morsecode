package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"time"
)

const lyricCoverageFile = "radio-lyric-coverage.json"

type lyricCoverage struct{ Timed, Plain, Ambiguous, Missing int }

func recordLyricCoverage(station string, msg lrclibSongMsg, now time.Time) error {
	if station == "" || !msg.RadioResponse || msg.Err != nil {
		return nil
	}
	path, err := appConfigPath(lyricCoverageFile)
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		days, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
		if err != nil {
			return err
		}
		if days == nil {
			days = make(map[string]map[string]lyricCoverage)
		}
		now = now.UTC()
		cutoff := now.AddDate(0, 0, -29).Format(time.DateOnly)
		for k := range days {
			if k < cutoff {
				delete(days, k)
			}
		}
		day := now.Format(time.DateOnly)
		if days[day] == nil {
			days[day] = make(map[string]lyricCoverage)
		}
		buckets := days[day]
		count := buckets[station]
		switch {
		case msg.RadioMissing:
			count.Missing++
		case msg.Content == "":
			count.Ambiguous++
		case msg.Provisional:
			count.Plain++
		default:
			count.Timed++
		}
		buckets[station] = count
		return saveStateJSON(path, days)
	})
}

func writeLyricCoverage(station string, out io.Writer, now time.Time) error {
	path, err := appConfigPath(lyricCoverageFile)
	if err != nil {
		return err
	}
	days, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	totals := make(map[string]lyricCoverage)
	cutoff := now.UTC().AddDate(0, 0, -29).Format(time.DateOnly)
	for day, buckets := range days {
		if day < cutoff || day > now.UTC().Format(time.DateOnly) {
			continue
		}
		for key, count := range buckets {
			if station != "" && key != station {
				continue
			}
			sum := totals[key]
			sum.Timed += count.Timed
			sum.Plain += count.Plain
			sum.Ambiguous += count.Ambiguous
			sum.Missing += count.Missing
			totals[key] = sum
		}
	}
	if len(totals) == 0 {
		_, err := fmt.Fprintln(out, "No recorded radio lyric lookup results in the last 30 days.")
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(totals)) {
		row := totals[key]
		if _, err := fmt.Fprintf(out, "%s · %d timed · %d plain · %d ambiguous · %d missing\n", key, row.Timed, row.Plain, row.Ambiguous, row.Missing); err != nil {
			return err
		}
	}
	return nil
}
