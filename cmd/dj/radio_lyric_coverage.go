package main

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
)

const lyricCoverageFile = "radio-lyric-coverage.json"

type lyricCoverage struct{ Timed, Plain, Ambiguous, Missing, Shown int }

func recordLyricCoverage(station string, msg lrclibSongMsg, now time.Time) error {
	if station == "" || !msg.RadioResponse || msg.Err != nil {
		return nil
	}
	return updateLyricCoverage(station, now, func(count *lyricCoverage) {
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
	})
}

func updateLyricCoverage(station string, now time.Time, record func(*lyricCoverage)) error {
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
		cutoff := now.AddDate(0, 0, 1-lyricCoverageRetention()).Format(time.DateOnly)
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
		record(&count)
		buckets[station] = count
		return saveStateJSON(path, days)
	})
}

func writeLyricCoverage(station string, out io.Writer, now time.Time) error {
	return writeLyricCoverageRange(station, out, now.UTC().AddDate(0, 0, 1-lyricCoverageRetention()).Format(time.DateOnly), now.UTC().Format(time.DateOnly))
}

func writeLyricCoverageRange(station string, out io.Writer, from, to string) error {

	path, err := appConfigPath(lyricCoverageFile)
	if err != nil {
		return err
	}
	days, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	totals := make(map[string]lyricCoverage)
	for day, buckets := range days {
		if day < from || day > to {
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
			sum.Shown += count.Shown
			totals[key] = sum
		}
	}
	if len(totals) == 0 {
		_, err := fmt.Fprintln(out, "No recorded radio lyric lookup results in this window.")
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(totals)) {
		row := totals[key]
		if _, err := fmt.Fprintf(out, "%s · %d timed · %d plain · %d ambiguous · %d missing · %d tracks showed timed cues\n", key, row.Timed, row.Plain, row.Ambiguous, row.Missing, row.Shown); err != nil {
			return err
		}
	}
	return nil
}

func compareLyricCoverage(args []string, out io.Writer) error {
	if len(args) < 4 || len(args) > 5 {
		return fmt.Errorf("use dj lyric-coverage compare FROM TO FROM TO [STATION_ID]")
	}
	for _, date := range args[:4] {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return fmt.Errorf("enter dates in YYYY-MM-DD format")
		}
	}
	if args[0] > args[1] || args[2] > args[3] {
		return fmt.Errorf("range start must precede its end")
	}
	station := ""
	if len(args) == 5 {
		station = args[4]
	}
	for i := 0; i < 4; i += 2 {
		fmt.Fprintf(out, "%s through %s UTC\n", args[i], args[i+1])
		if err := writeLyricCoverageRange(station, out, args[i], args[i+1]); err != nil {
			return err
		}
	}
	return nil
}

func (m model) observeTimedLyricDisplay(now time.Time) model {
	if m.CurrentStationID == "" || m.RadioLyricDisplayRecorded || !m.LyricsVisible || m.ObservationHistory == nil || m.ObservationHistory.Paused ||
		!m.RadioLyricsClock.playing || m.CurrentCue < 0 || m.CurrentCue >= len(m.playbackLyricsSong().Timeline) ||
		m.lyricPlaybackPosition() < m.Song.Timeline[m.CurrentCue].Time {
		return m
	}
	cue := strings.Join(strings.Fields(ui.PlainLine(m.Song.Timeline[m.CurrentCue].Text)), " ")
	if cue == "" {
		return m
	}
	rendered := m.renderPresentation()
	if !slices.ContainsFunc(strings.Split(ansi.Strip(rendered), "\n"), func(line string) bool {
		return strings.Contains(strings.Join(strings.Fields(line), " "), cue)
	}) {
		return m
	}
	m.RadioLyricDisplayRecorded = true
	_ = updateLyricCoverage(m.CurrentStationID, now, func(row *lyricCoverage) { row.Shown++ })
	return m
}
