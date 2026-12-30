package main

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func stationDiscoveryDigest(out io.Writer, now time.Time) error {
	return reviewStationDigest("", nil, out, now)
}

func reviewStationDigest(name string, in io.Reader, out io.Writer, now time.Time) error {
	m, err := stationSimulationModel()
	if err != nil {
		return err
	}
	path, err := appConfigPath(stationTrialFile)
	if err != nil {
		return err
	}
	trials, err := readOptionalJSON[map[string]string](path)
	if err != nil {
		return err
	}
	heard := make(map[string]bool)
	for _, event := range m.ObservationHistory.StationOutcomes() {
		if event.Kind == observation.StationTuneConfirmed {
			heard[event.StationID] = true
		}
	}
	tastes := make(map[string]int)
	for _, listen := range m.ObservationHistory.RadioListens() {
		if listen.PlayedAt.After(now.AddDate(0, 0, -30)) && !listen.PlayedAt.After(now) {
			tastes[listen.StationID]++
			heard[listen.StationID] = true
		}
	}
	type row struct {
		id, name string
		score    int
		reasons  []string
	}
	var rows []row
	excluded := m.automaticExclusions()
	for _, s := range radio.Stations {
		if stationTrialOutcome(s, trials) != "" || heard[s.ID] || slices.Contains(excluded, s.ID) || slices.ContainsFunc(s.Aliases, func(id string) bool { return heard[id] }) {
			continue
		}
		r := row{id: s.ID, name: s.Name}
		for _, other := range radio.Stations {
			if stationTrialOutcome(other, trials) == "dismiss" {
				continue
			}
			plays := tastes[other.ID]
			for _, alias := range other.Aliases {
				plays += tastes[alias]
			}
			kept := stationTrialOutcome(other, trials) == "keep"
			if kept {
				plays += 2
			}
			if plays == 0 {
				continue
			}
			prior := r.score
			if s.Genre != "" && strings.EqualFold(s.Genre, other.Genre) {
				r.score += 2 * plays
				r.reasons = append(r.reasons, "genre "+s.Genre)
			}
			for _, tag := range s.Tags {
				if slices.ContainsFunc(other.Tags, func(t string) bool { return strings.EqualFold(t, tag) }) {
					r.score += plays
					r.reasons = append(r.reasons, "tag "+tag)
				}
			}
			if kept && r.score > prior {
				r.reasons = append(r.reasons, "related to kept station "+other.Name)
			}
		}
		slices.Sort(r.reasons)
		r.reasons = slices.Compact(r.reasons)
		if r.score > 0 {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b row) int { return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.id, b.id)) })
	rows = rows[:min(10, len(rows))]
	for i, r := range rows {
		fmt.Fprintf(out, "%d · %s · %q · %s\n", i+1, r.id, r.name, strings.Join(r.reasons, ", "))
	}
	if name != "" && len(rows) > 0 {
		if !validQueueName(name) {
			return fmt.Errorf("choose a valid collection name")
		}
		fmt.Fprintln(out, "Enter the pick numbers to save, separated by spaces.")
		scanner := bufio.NewScanner(in)
		if !scanner.Scan() || strings.TrimSpace(scanner.Text()) == "" {
			return scanner.Err()
		}
		numbers, err := reviewedQueueNumbers(scanner.Text(), len(rows))
		if err != nil {
			return err
		}
		collection := stationCollection{Name: name, Evidence: make(map[string][]string)}
		for _, number := range numbers {
			row := rows[number-1]
			collection.IDs = append(collection.IDs, row.id)
			collection.Evidence[row.id] = row.reasons
		}
		dir, err := stationCollectionsDir()
		if err != nil {
			return err
		}
		return writeStateJSON(filepath.Join(dir, collection.key()+".json"), collection, false)
	}
	if len(rows) == 0 {
		_, err = fmt.Fprintln(out, "No unheard stations related to recent qualified listens or kept discovery picks.")
	}
	return err
}

func showStationDiscoveryEvidence(name string, out io.Writer) error {
	dir, err := stationCollectionsDir()
	if err != nil {
		return err
	}
	collections, err := readStationCollections(dir)
	if err != nil {
		return err
	}
	path, err := appConfigPath(stationTrialFile)
	if err != nil {
		return err
	}
	trials, err := readOptionalJSON[map[string]string](path)
	if err != nil {
		return err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	for _, collection := range collections {
		if !strings.EqualFold(collection.Name, name) {
			continue
		}
		for _, id := range collection.IDs {
			var status string
			if i := trialStationIndex(stations, id); i >= 0 {
				status = stationTrialOutcome(stations[i], trials)
			}
			if status != "" {
				status = " · " + status
			}
			fmt.Fprintf(out, "%s · %s%s\n", id, strings.Join(collection.Evidence[id], ", "), status)
		}
		return nil
	}
	return fmt.Errorf("station collection is unavailable")
}
