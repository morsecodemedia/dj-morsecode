package main

import (
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func (m model) stageBroadcast(phase int, now time.Time) (radio.Station, string, time.Duration, bool) {
	return m.stageBroadcastAt(phase, now, now)
}

func (m model) stageBroadcastAt(phase int, now, checkedAt time.Time) (radio.Station, string, time.Duration, bool) {
	stage := m.DJSet.Custom[phase]
	if stage.ShowStation == "" || slices.Contains(m.automaticExclusions(), stage.ShowStation) {
		return radio.Station{}, "", 0, false
	}
	station, ok := radio.Find(stage.ShowStation)
	if !ok {
		return radio.Station{}, "", 0, false
	}
	followed, _ := readFollowedRadioShows()
	if !slices.ContainsFunc(followed, func(show followedRadioShow) bool {
		return show.StationID == station.ID && strings.EqualFold(show.Title, stage.ShowTitle)
	}) {
		return radio.Station{}, "", 0, false
	}
	address := guideScheduleURL(*station)
	if strings.HasPrefix(address, localSchedulePrefix) {
		path, err := scheduleCachePath(address, false)
		if err != nil {
			return radio.Station{}, "", 0, false
		}
		raw, err := readOptionalJSON[string](path + ".import")
		if err != nil {
			return radio.Station{}, "", 0, false
		}
		schedule, err := importedCalendarSchedule(raw, now)
		if err != nil {
			return radio.Station{}, "", 0, false
		}
		for _, show := range schedule.Programs {
			remaining := show.End.Sub(now)
			if !show.Cancelled && !show.Start.After(now) && remaining > 0 && remaining <= 2*time.Hour && strings.EqualFold(show.Title, stage.ShowTitle) {
				return *station, show.Title, remaining, true
			}
		}
	}

	for _, week := range []bool{true, false} {
		path, err := scheduleCachePath(address, week)
		if err != nil {
			continue
		}
		cached, _ := readOptionalJSON[cachedRadioSchedule](path)
		if cached.Checked.IsZero() || checkedAt.Sub(cached.Checked) > 12*time.Hour || cached.Checked.After(checkedAt) {
			continue
		}
		schedule := applyScheduleExceptions(address, cached.Data, now)
		for _, show := range schedule.Programs {
			remaining := show.End.Sub(now)
			if !show.Cancelled && !show.Start.After(now) && remaining > 0 && remaining <= 2*time.Hour && strings.EqualFold(show.Title, stage.ShowTitle) {
				return *station, show.Title, remaining, true
			}
		}
	}
	return radio.Station{}, "", 0, false
}

func (m model) compactShow() string {
	if m.CurrentStationID == "" {
		return ""
	}
	now := time.Now()
	var current, next radioProgram
	consider := func(program radioProgram) {
		if program.Cancelled || !program.End.After(now) {
			return
		}
		if !program.Start.After(now) {
			if current.Start.IsZero() || program.Start.After(current.Start) {
				current = program
			}
		} else if next.Start.IsZero() || program.Start.Before(next.Start) {
			next = program
		}
	}
	if m.CompactSchedule.Station == m.CurrentStationID {
		for _, program := range m.CompactSchedule.Programs {
			consider(program)
		}
	}
	for _, airing := range m.ShowCalendar.Entries {
		if airing.Show.StationID == m.CurrentStationID {
			consider(airing.Program)
		}
	}
	if m.ShowGuide.Index >= 0 && m.ShowGuide.Index < len(m.ShowGuide.Stations) && m.ShowGuide.Stations[m.ShowGuide.Index].ID == m.CurrentStationID {
		for _, program := range m.ShowGuide.Schedule.Programs {
			consider(program)
		}
	}
	if !current.Start.IsZero() {
		return "On air · " + current.Title
	}
	if !next.Start.IsZero() {
		return "Next show · " + next.Title + " · " + next.Start.Local().Format("15:04")
	}
	return ""
}

type compactSchedule struct {
	Station  string
	Checked  time.Time
	Programs []radioProgram
}

func (m model) refreshCompactSchedule(now time.Time) model {
	if m.CurrentStationID == "" {
		return m
	}
	view := &m.CompactSchedule
	if view.Station == m.CurrentStationID && now.Sub(view.Checked) < time.Minute {
		return m
	}
	*view = compactSchedule{Station: m.CurrentStationID, Checked: now}
	station, ok := radio.Find(view.Station)
	if !ok {
		return m
	}
	address := guideScheduleURL(*station)
	if address == "" {
		return m
	}
	var latest time.Time
	for _, week := range []bool{true, false} {
		path, err := scheduleCachePath(address, week)
		if err != nil {
			continue
		}
		cached, _ := readOptionalJSON[cachedRadioSchedule](path)
		if cached.Checked.After(latest) && now.Sub(cached.Checked) < 24*time.Hour {
			latest, view.Programs = cached.Checked, applyScheduleExceptions(address, cached.Data, now).Programs
		}
	}
	return m
}
