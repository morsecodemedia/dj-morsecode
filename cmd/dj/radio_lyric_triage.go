package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const lyricTriageFile = "radio-lyric-triage.json"

type lyricTriageEntry struct {
	Artist, Title, Album string
	DurationMS           int64
	Last                 time.Time
	Counts               map[string]int
}

func recordLyricTriage(artist, title, album string, msg lrclibSongMsg, now time.Time) error {
	if os.Getenv("DJ_MORSECODE_LYRIC_TRIAGE") != "1" || !msg.RadioResponse || artist == "" || title == "" {
		return nil
	}
	reason := ""
	switch {
	case msg.Err != nil:
		reason = "provider unavailable"
	case msg.RadioMissing:
		reason = "no lyric candidate"
	case msg.Content == "":
		reason = "ambiguous version"
	case msg.Provisional:
		reason = "plain lyrics only"
	}
	_, key := lyricMissKeys(artist, title, album, msg.Duration)
	path, err := appConfigPath(lyricTriageFile)
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		entries, err := readOptionalJSON[map[string]lyricTriageEntry](path)
		if err != nil {
			return err
		}
		if entries == nil {
			entries = make(map[string]lyricTriageEntry)
		}
		removed := false
		for k, e := range entries {
			if !e.Last.After(now.AddDate(0, 0, -30)) || e.Last.After(now) {
				delete(entries, k)
				removed = true
			}
		}
		if reason == "" {
			if _, found := entries[key]; !found && !removed {
				return nil
			}
			delete(entries, key)
		} else {
			e := entries[key]
			e.Artist, e.Title, e.Album = triageLabel(artist), triageLabel(title), triageLabel(album)
			e.Last, e.DurationMS = now, msg.Duration.Milliseconds()
			if e.Counts == nil {
				e.Counts = make(map[string]int)
			}
			e.Counts[reason] = min(10000, e.Counts[reason]+1)
			entries[key] = e
		}
		keys := slices.Sorted(maps.Keys(entries))
		slices.SortStableFunc(keys, func(a, b string) int { return entries[b].Last.Compare(entries[a].Last) })
		for _, k := range keys[min(256, len(keys)):] {
			delete(entries, k)
		}
		return saveStateJSON(path, entries)
	})
}

func triageLabel(value string) string {
	return strings.Clone(ansi.Truncate(strings.Join(strings.Fields(ansi.Strip(value)), " "), 150, "…"))
}

func writeLyricTriage(out io.Writer, now time.Time) error {
	path, err := appConfigPath(lyricTriageFile)
	if err != nil {
		return err
	}
	entries, err := readOptionalJSON[map[string]lyricTriageEntry](path)
	if err != nil {
		return err
	}
	total := func(e lyricTriageEntry) int {
		var sum int
		for _, count := range e.Counts {
			sum += count
		}
		return sum
	}
	cutoff := now.AddDate(0, 0, -30)
	maps.DeleteFunc(entries, func(_ string, e lyricTriageEntry) bool {
		return e.Last.Before(cutoff) || e.Last.After(now) || total(e) < 2
	})
	keys := slices.Sorted(maps.Keys(entries))
	slices.SortStableFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(total(entries[b]), total(entries[a])), entries[b].Last.Compare(entries[a].Last))
	})
	if len(keys) == 0 {
		_, err := fmt.Fprintln(out, "No recurring lyric misses in the last 30 days. To collect them locally, launch with DJ_MORSECODE_LYRIC_TRIAGE=1.")
		return err
	}
	for _, key := range keys {
		e := entries[key]
		fmt.Fprintf(out, "%q — %q · album %q · duration %d ms\n", e.Artist, e.Title, e.Album, e.DurationMS)
		for _, reason := range []string{"provider unavailable", "no lyric candidate", "ambiguous version", "plain lyrics only"} {
			if count := e.Counts[reason]; count > 0 {
				fmt.Fprintf(out, "  %s: %d\n", reason, count)
			}
		}
	}
	_, err = fmt.Fprintln(out, "Use lyric-retry to clear a cached miss. Review alternate records or import a local LRC from Track Context during the next airing.")
	return err
}
