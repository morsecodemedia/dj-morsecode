package main

import (
	"fmt"
	"io"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

const stationTrialFile = "station-discovery-trials.json"

func updateStationTrial(id, action string, out io.Writer) error {
	switch action {
	case "tried", "keep", "dismiss", "clear":
	default:
		return fmt.Errorf("use tried, keep, dismiss, or clear")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	i := trialStationIndex(stations, id)
	if i < 0 {
		return fmt.Errorf("unknown station ID")
	}
	station := stations[i]
	path, err := appConfigPath(stationTrialFile)
	if err != nil {
		return err
	}
	if err := withStateLock(path, func() error {
		entries, err := readOptionalJSON[map[string]string](path)
		if err != nil {
			return err
		}
		if entries == nil {
			entries = make(map[string]string)
		}
		for _, alias := range station.Aliases {
			delete(entries, alias)
		}
		if action == "clear" {
			delete(entries, station.ID)
		} else {
			entries[station.ID] = action
		}
		return saveStateJSON(path, entries)
	}); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s · discovery outcome %s\n", station.ID, action)
	return err
}

func stationTrialOutcome(station radio.Station, entries map[string]string) string {
	if value := entries[station.ID]; value != "" {
		return value
	}
	for _, alias := range station.Aliases {
		if value := entries[alias]; value != "" {
			return value
		}
	}
	return ""
}

func trialStationIndex(stations []radio.Station, id string) int {
	return slices.IndexFunc(stations, func(station radio.Station) bool {
		return station.ID == id || slices.Contains(station.Aliases, id)
	})
}
