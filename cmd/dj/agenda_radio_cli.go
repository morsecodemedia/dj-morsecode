package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func agendaRadioCLI(ctx context.Context, args []string, out io.Writer, now time.Time) error {
	if len(args) != 2 {
		return fmt.Errorf("use agenda-radio refresh|details STATION_ID")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	index := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == args[1] })
	if index < 0 {
		return fmt.Errorf("unknown station")
	}
	station := stations[index]
	address := guideScheduleURL(station)
	if address == "" {
		return fmt.Errorf("station has no schedule source")
	}
	switch args[0] {
	case "refresh":
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		schedule, err := fetchStationSchedule(ctx, address, true)
		if err != nil {
			return err
		}
		status := "fresh"
		if !schedule.CachedAt.IsZero() {
			status = "cached fallback"
		}
		_, err = fmt.Fprintf(out, "%q · %d programmes · %s\n", station.Name, len(schedule.Programs), status)
		return err
	case "details":
		schedule, err := readAgendaRadio(station, now, now.AddDate(0, 0, 7), now)
		if err != nil {
			return err
		}
		shows, err := readFollowedRadioShows()
		if err != nil {
			return err
		}
		for _, program := range schedule.Programs {
			if !program.End.After(now) || !program.Start.Before(now.AddDate(0, 0, 7)) {
				continue
			}
			status := "upcoming"
			switch {
			case program.Cancelled:
				status = "canceled"
			case !program.Start.After(now):
				status = "on air"
			}
			followed := slices.ContainsFunc(shows, func(s followedRadioShow) bool { return s.StationID == station.ID && showMatches(s, program) })
			fmt.Fprintf(out, "%s · %q · %s · followed %t\n", program.Start.In(now.Location()).Format(time.RFC3339), program.Title, status, followed)
			if program.Presenter != "" || program.Language != "" || program.Topic != "" {
				fmt.Fprintf(out, "  Presenter %q · Language %q · Topic %q\n", program.Presenter, program.Language, program.Topic)
			}
			if program.Description != "" && program.Description != program.Presenter {
				fmt.Fprintf(out, "  %q\n", program.Description)
			}
		}
		if !schedule.CachedAt.IsZero() {
			fmt.Fprintf(out, "Cached %s\n", schedule.CachedAt.In(now.Location()).Format(time.RFC3339))
		}
		fmt.Fprintf(out, "Station ID %q\n", station.ID)
		return nil
	default:
		return fmt.Errorf("choose refresh or details")
	}
}
