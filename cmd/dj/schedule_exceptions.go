package main

import (
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

// scheduleExceptions is private per-user configuration. Dates use the schedule's
// local calendar date; station URLs are canonicalized before matching.
type scheduleExceptions struct {
	Entries []scheduleException `json:"entries"`
}

type scheduleException struct {
	StationURL  string        `json:"station_url"`
	Date        string        `json:"date"`
	ShowID      string        `json:"show_id,omitempty"`
	Title       string        `json:"title,omitempty"`
	Action      string        `json:"action"` // cancel or replace
	Replacement *radioProgram `json:"replacement,omitempty"`
}

func applyScheduleExceptions(address string, schedule stationSchedule, now time.Time) stationSchedule {
	path, err := appConfigPath("schedule-exceptions.json")
	if err != nil {
		return schedule
	}
	config, err := readOptionalJSON[scheduleExceptions](path)
	if err != nil {
		return schedule
	}
	loc, err := time.LoadLocation(schedule.TimeZone)
	if err != nil {
		return schedule
	}
	for _, exception := range config.Entries {
		endpoint, err := canonicalScheduleURL(exception.StationURL)
		if err != nil || endpoint != address {
			continue
		}
		day, err := time.Parse("2006-01-02", exception.Date)
		if err != nil {
			continue
		}
		if (exception.Action == "cancel" || exception.Action == "replace") && exception.ShowID == "" && strings.TrimSpace(exception.Title) == "" {
			continue
		}
		matched := false
		out := make([]radioProgram, 0, len(schedule.Programs)+1)
		for _, p := range schedule.Programs {
			pday := p.Start.In(loc).Format("2006-01-02")
			match := pday == day.Format("2006-01-02") && (exception.ShowID == "" || exception.ShowID == p.ShowID) && (exception.Title == "" || strings.EqualFold(strings.TrimSpace(exception.Title), strings.TrimSpace(p.Title)))
			if match && exception.Action == "cancel" {
				matched = true
				continue
			}
			if match && exception.Action == "replace" && exception.Replacement != nil {
				r := *exception.Replacement
				if r.Start.IsZero() {
					r.Start = p.Start
				}
				if r.End.IsZero() {
					r.End = p.End
				}
				if strings.TrimSpace(r.Title) == "" || !r.End.After(r.Start) || r.Start.In(loc).Format("2006-01-02") != exception.Date {
					out = append(out, p)
					continue
				}
				r.AiringID, r.OriginalStart, r.OriginalSeries = p.AiringID, p.OriginalStart, p.OriginalSeries
				if r.OriginalSeries == "" {
					r.OriginalSeries = p.ShowID
					if r.OriginalSeries == "" {
						r.OriginalSeries = strings.ToLower(p.Title)
					}
				}
				if r.OriginalStart.IsZero() {
					r.OriginalStart = p.Start
				}
				if r.ShowID == "" {
					r.ShowID = p.ShowID
				}
				out = append(out, r)
				matched = true
				continue
			}
			out = append(out, p)
		}
		if exception.Action == "special" && exception.Replacement != nil && !exception.Replacement.Start.Before(now.AddDate(0, 0, -1)) &&
			exception.Replacement.Start.Before(now.AddDate(0, 0, 31)) &&
			exception.Replacement.Start.In(loc).Format("2006-01-02") == exception.Date &&
			exception.Replacement.End.After(exception.Replacement.Start) && strings.TrimSpace(exception.Replacement.Title) != "" {
			out = append(out, *exception.Replacement)
			matched = true
		}
		if matched {
			schedule.Programs = out
		}
	}
	slices.SortStableFunc(schedule.Programs, func(a, b radioProgram) int { return a.Start.Compare(b.Start) })
	return schedule
}

func canonicalScheduleURL(address string) (string, error) {
	endpoint, err := remote.URL(address, nil)
	if err != nil {
		return "", err
	}
	return endpoint.String(), nil
}
