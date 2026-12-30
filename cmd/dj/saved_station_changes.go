package main

import (
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type savedStationBaseline struct {
	Endpoints []string
	Aliases   []string
	Schedule  string
}

func savedStationChanges(save bool, out io.Writer) error {
	m, err := stationSimulationModel()
	if err != nil {
		return err
	}
	follows, err := readFollowedRadioShows()
	if err != nil {
		return err
	}
	ids := m.Favorites.IDs()
	for _, show := range follows {
		ids = append(ids, show.StationID)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	current := make(map[string]savedStationBaseline)
	for _, id := range ids {
		s, ok := radio.Find(id)
		if !ok {
			continue
		}
		row := savedStationBaseline{Aliases: slices.Clone(s.Aliases), Schedule: radioEndpointKey(s.ID, guideScheduleURL(*s))}
		for _, address := range s.Endpoints(radio.StreamPreference{}) {
			row.Endpoints = append(row.Endpoints, radioEndpointKey(s.ID, address))
		}
		current[id] = row
	}
	path, err := appConfigPath("saved-station-baseline.json")
	if err != nil {
		return err
	}
	before, err := readOptionalJSON[map[string]savedStationBaseline](path)
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(before)) {
		old := before[id]
		next, ok := current[id]
		if !ok {
			fmt.Fprintf(out, "%q · no longer in saved stations\n", id)
			continue
		}
		if !slices.Equal(old.Endpoints, next.Endpoints) {
			fmt.Fprintf(out, "%q · endpoints changed\n", id)
		}
		if !slices.Equal(old.Aliases, next.Aliases) {
			fmt.Fprintf(out, "%q · aliases changed\n", id)
		}
		if old.Schedule != next.Schedule {
			fmt.Fprintf(out, "%q · schedule source changed\n", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(current)) {
		if _, ok := before[id]; !ok {
			fmt.Fprintf(out, "%q · new saved station in baseline\n", id)
		}
	}
	if !save {
		return nil
	}
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[map[string]savedStationBaseline](path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(before, latest) {
			return errStateChanged
		}
		return saveStateJSON(path, current)
	})
}
