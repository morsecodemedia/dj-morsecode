package main

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type followedScheduleChange struct {
	Title, Action string
	Old, New      time.Time
}

func compareFollowedAirings(show followedRadioShow, before, after stationSchedule, now time.Time) []followedScheduleChange {
	type key struct{ year, day int }
	group := func(s stationSchedule) map[key][]radioProgram {
		rows := make(map[key][]radioProgram)
		loc := time.Local
		if loaded, err := time.LoadLocation(s.TimeZone); err == nil {
			loc = loaded
		}
		for _, p := range s.Programs {
			if p.Start.Before(now) || !showMatches(show, p) {
				continue
			}
			at := p.Start.In(loc)
			k := key{at.Year(), at.YearDay()}
			rows[k] = append(rows[k], p)
		}
		return rows
	}
	old, next := group(before), group(after)
	var changes []followedScheduleChange
	for k, rows := range next {
		previous := old[k]
		if len(rows) == 1 && len(previous) == 1 {
			p, q := previous[0], rows[0]
			switch {
			case q.Cancelled && !p.Cancelled:
				changes = append(changes, followedScheduleChange{show.Title, "cancelled", p.Start, q.Start})
			case !q.Cancelled && !p.Start.Equal(q.Start):
				changes = append(changes, followedScheduleChange{show.Title, "moved", p.Start, q.Start})
			case !q.Cancelled && p.Cancelled:
				changes = append(changes, followedScheduleChange{show.Title, "reinstated", p.Start, q.Start})
			}
			continue
		}
		for _, q := range rows {
			if !q.Cancelled && !slices.ContainsFunc(previous, func(p radioProgram) bool { return p.Start.Equal(q.Start) }) {
				changes = append(changes, followedScheduleChange{show.Title, "new airing", time.Time{}, q.Start})
			}
		}
	}
	// A missing program is only meaningful while the new schedule still covers its day.
	for k, rows := range old {
		if len(next[k]) != 0 {
			continue
		}
		for _, p := range rows {
			covered := slices.ContainsFunc(after.Programs, func(q radioProgram) bool { return !q.Start.After(p.Start) && q.End.After(p.Start) })
			if covered && !p.Cancelled {
				changes = append(changes, followedScheduleChange{show.Title, "no longer listed", p.Start, p.Start})
			}
		}
	}
	slices.SortStableFunc(changes, func(a, b followedScheduleChange) int { return a.New.Compare(b.New) })
	return changes
}

func reportFollowedScheduleChanges(out io.Writer, now time.Time) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	shows, err := readFollowedRadioShows()
	if err != nil {
		return err
	}
	count := 0
	stations := catalog.Stations()
	for _, show := range shows {
		i := slices.IndexFunc(stations, func(s radio.Station) bool { return s.ID == show.StationID })
		if i < 0 {
			continue
		}
		address := guideScheduleURL(stations[i])
		if address == "" {
			continue
		}
		path, err := scheduleCachePath(address, true)
		if err != nil {
			return err
		}
		previous, err := readOptionalJSON[cachedRadioSchedule](path + ".previous")
		if err != nil {
			return err
		}
		current, err := readOptionalJSON[cachedRadioSchedule](path)
		if err != nil {
			return err
		}
		if previous.Checked.IsZero() || current.Checked.IsZero() {
			continue
		}
		for _, change := range compareFollowedAirings(show, previous.Data, current.Data, now) {
			when := change.New.Local().Format(time.RFC3339)
			if change.Action == "moved" {
				when = change.Old.Local().Format(time.RFC3339) + " → " + when
			}
			fmt.Fprintf(out, "%s · %s · %s · %s\n", show.StationID, ui.PlainLine(change.Title), change.Action, when)
			count++
		}
	}
	if count == 0 {
		_, err = fmt.Fprintln(out, "No followed-show changes in the last two successful weekly snapshots.")
	}
	return err
}
