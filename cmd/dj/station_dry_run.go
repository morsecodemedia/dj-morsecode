package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func stationSelectionDryRun(name string, omitted []string, out io.Writer) error {
	preset := slices.IndexFunc(radio.Presets, func(p radio.Preset) bool { return strings.EqualFold(name, p.ID) || strings.EqualFold(name, p.Name) })
	if preset < 0 {
		return fmt.Errorf("choose an existing vibe")
	}
	m, err := stationSimulationModel()
	if err != nil {
		return err
	}

	intent := radio.VibeIntent(radio.Presets[preset])
	excluded := append(m.automaticExclusions(), omitted...)
	trace := stationSelectionTrace{weights: make(map[string]int), constrained: make(map[string]bool)}
	result, reasons, ok := m.chooseProgrammedStationWithTrace(intent, excluded, &trace)
	for _, s := range radio.Stations {
		message := "excluded by vibe criteria"
		switch {
		case !intent.Criteria.Matches(s):
		case slices.Contains(excluded, s.ID):
			message = "excluded for this run"
		case trace.weights[s.ID] > 0:
			message = fmt.Sprintf("eligible · weight %d", trace.weights[s.ID])
		case slices.Contains(trace.cooling, s.ID):
			message = "deferred during tune cooldown"
		case trace.constrained[s.ID]:
			message = "deferred by station rotation constraints"
		case m.StationHistory.ContainsRecent(s.ID, trace.recency):
			message = "deferred by recent visits"
		default:
			message = "outside the selected candidate pool"
		}
		fmt.Fprintf(out, "%s · %s\n", s.ID, message)
	}
	if ok {
		fmt.Fprintf(out, "Simulated choice · %s\n", result.ID)
		for _, reason := range reasons {
			fmt.Fprintln(out, reason)
		}
	} else {
		fmt.Fprintln(out, "No eligible station.")
	}
	return nil
}

func stationSimulationModel() (model, error) {

	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return model{}, err
	}
	radio.Stations = catalog.Stations()
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return model{}, err
	}
	m := model{ObservationHistory: sink}
	m.Favorites, err = radio.OpenUserFavorites()
	if err != nil {
		return model{}, err
	}
	m.ReducedStations, err = radio.OpenUserReducedStations()
	if err != nil {
		return model{}, err
	}
	m.HiddenStations, err = radio.OpenUserHiddenStations()
	if err != nil {
		return model{}, err
	}
	m.StationVariety, err = loadStationVariety()
	if err != nil {
		return model{}, err
	}
	outcomes := sink.StationOutcomes()
	slices.SortStableFunc(outcomes, func(a, b observation.StationObservation) int { return a.ObservedAt.Compare(b.ObservedAt) })
	for _, event := range outcomes {
		if event.Kind == observation.StationTuneConfirmed {
			m.StationHistory.Add(event.StationID, event.ObservedAt)
		}
	}
	return m, nil
}
