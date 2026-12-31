package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

// writeFollowedShowsICalendar exports publisher-confirmed airings for followed shows.
// Publisher schedules are obtained through fetchStationSchedule, which uses the
// existing validated adapters and cache; this function never requests stream audio.
func writeFollowedShowsICalendar(ctx context.Context, out io.Writer, shows []followedRadioShow, now time.Time) error {
	return writeFollowedShowsICalendarWith(ctx, out, shows, now, fetchStationSchedule)
}

func writeFollowedShowsICalendarWith(ctx context.Context, out io.Writer, shows []followedRadioShow, now time.Time,
	fetch func(context.Context, string, ...bool) (stationSchedule, error)) error {
	byURL := make(map[string][]followedRadioShow)
	for _, show := range shows {
		if station, ok := radio.Find(show.StationID); ok {
			if address := guideScheduleURL(*station); address != "" {
				byURL[address] = append(byURL[address], show)
			}
		}
	}
	var entries []showAiring
	end := now.AddDate(0, 0, 7)
	for _, address := range slices.Sorted(maps.Keys(byURL)) {
		schedule, err := fetch(ctx, address, true)
		if err != nil {
			return fmt.Errorf("fetch publisher schedule: %w", err)
		}
		for _, program := range schedule.Programs {
			if program.Cancelled || !program.End.After(now) || !program.Start.Before(end) {
				continue
			}
			for _, show := range byURL[address] {
				if showMatches(show, program) {
					entries = append(entries, showAiring{show, program, !schedule.CachedAt.IsZero()})
				}
			}
		}
	}
	slices.SortStableFunc(entries, func(a, b showAiring) int {
		if order := a.Program.Start.Compare(b.Program.Start); order != 0 {
			return order
		}
		if order := strings.Compare(a.Show.StationID, b.Show.StationID); order != 0 {
			return order
		}
		return strings.Compare(a.Show.Title, b.Show.Title)
	})
	if _, err := io.WriteString(out, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//DJ MorseCode//Followed Shows//EN\r\nCALSCALE:GREGORIAN\r\n"); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, entry := range entries {
		uid := icalUID(entry.Show, entry.Program)
		if seen[uid] {
			continue
		}
		seen[uid] = true
		lines := []string{"BEGIN:VEVENT", "UID:" + uid,
			"DTSTAMP:" + now.UTC().Format("20060102T150405Z"),
			"DTSTART:" + entry.Program.Start.UTC().Format("20060102T150405Z"),
			"DTEND:" + entry.Program.End.UTC().Format("20060102T150405Z"),
			"SUMMARY:" + icalEscape(entry.Show.Title)}
		if description := strings.TrimSpace(entry.Program.Description); description != "" {
			lines = append(lines, "DESCRIPTION:"+icalEscape(description))
		}
		if entry.Cached {
			lines = append(lines, "STATUS:TENTATIVE")
		}
		lines = append(lines, "END:VEVENT")
		for _, line := range lines {
			if err := writeICalendarLine(out, line); err != nil {
				return err
			}
		}
	}
	_, err := io.WriteString(out, "END:VCALENDAR\r\n")
	return err
}

func icalEscape(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, ";", `\;`)
	value = strings.ReplaceAll(value, ",", `\,`)
	value = strings.ReplaceAll(value, "\r\n", `\n`)
	value = strings.ReplaceAll(value, "\r", `\n`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	return value
}

func icalUID(show followedRadioShow, program radioProgram) string {
	identity := show.ShowID
	if identity == "" {
		identity = strings.ToLower(show.Title)
	}
	if program.OriginalSeries != "" {
		identity = program.OriginalSeries
	}
	key := strings.Join([]string{show.StationID, identity, program.Start.UTC().Format(time.RFC3339)}, "\x00")
	if program.AiringID != "" {
		key = show.StationID + "\x00" + program.AiringID
	} else if !program.OriginalStart.IsZero() {
		key = strings.Join([]string{show.StationID, identity, program.OriginalStart.UTC().Format(time.RFC3339)}, "\x00")
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:]) + "@dj-morsecode"
}

func writeICalendarLine(out io.Writer, line string) error {
	for len(line) > 75 {
		end := 75
		for end > 0 && !utf8.RuneStart(line[end]) {
			end--
		}
		if _, err := io.WriteString(out, line[:end]+"\r\n"); err != nil {
			return err
		}
		line = " " + line[end:]
	}
	_, err := io.WriteString(out, line+"\r\n")
	return err
}

func exportFollowedCalendar(destination string) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	radio.Stations = catalog.Stations()
	shows, err := readFollowedRadioShows()
	if err != nil {
		return err
	}
	file, err := stateFile(destination)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return finishStateExport(file, writeFollowedShowsICalendar(ctx, file, shows, time.Now()))
}
