package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func (m model) interludeShow(now time.Time) *radioProgram {
	for _, row := range m.ShowCalendar.Entries {
		if row.Show.StationID == m.CurrentStationID && !row.Cached && !row.Program.Cancelled &&
			!now.Before(row.Program.Start) && now.Before(row.Program.End) {
			show := row.Program
			return &show
		}
	}
	if station, ok := m.CurrentStation(); ok && guideScheduleURL(*station) != "" {
		schedule, err := readAgendaRadio(*station, now, now.Add(time.Minute), now)
		if err == nil && (schedule.CachedAt.IsZero() || now.Sub(schedule.CachedAt) <= 30*time.Minute) {
			for _, show := range schedule.Programs {
				if !show.Cancelled && !now.Before(show.Start) && now.Before(show.End) {
					return &show
				}
			}
		}
	}
	return nil
}

func interludeShowStatus(station radio.Station, saved *radioProgram, now time.Time) string {
	if saved == nil {
		return ""
	}
	schedule, err := readAgendaRadio(station, now.Add(-6*time.Hour), now.AddDate(0, 0, 7), now)
	if err != nil || len(schedule.Programs) == 0 || !schedule.CachedAt.IsZero() && now.Sub(schedule.CachedAt) > 30*time.Minute {
		if !now.Before(saved.End) {
			return fmt.Sprintf("%q was scheduled to end at %s. Returning to station.", saved.Title, saved.End.Local().Format("15:04"))
		}
		return fmt.Sprintf("Current airtime for %q is unverified. Returning to station.", saved.Title)
	}
	return describeInterludeShow(*saved, schedule.Programs, now)
}

func describeInterludeShow(saved radioProgram, programs []radioProgram, now time.Time) string {
	var upcoming *radioProgram
	for _, show := range programs {
		same := strings.EqualFold(saved.Title, show.Title)
		if saved.ShowID != "" && show.ShowID != "" {
			same = saved.ShowID == show.ShowID
		}
		if !same {
			continue
		}
		if show.Cancelled && show.Start.Equal(saved.Start) {
			return fmt.Sprintf("%q was canceled. Returning to station.", saved.Title)
		}
		if show.Cancelled {
			continue
		}
		if !now.Before(show.Start) && now.Before(show.End) {
			return fmt.Sprintf("Returning to %q, currently on air.", show.Title)
		}
		if show.Start.After(now) && (upcoming == nil || show.Start.Before(upcoming.Start)) {
			copy := show
			upcoming = &copy
		}
	}
	if upcoming != nil {
		return fmt.Sprintf("%q next airs %s. Returning to station.", saved.Title, upcoming.Start.Local().Format("Mon 15:04"))
	}
	return fmt.Sprintf("%q is no longer on air. Returning to station.", saved.Title)
}
