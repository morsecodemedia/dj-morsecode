package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func stationDiscoveryDigest(out io.Writer, now time.Time) error {
	m, err := stationSimulationModel()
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
		if heard[s.ID] || slices.Contains(excluded, s.ID) || slices.ContainsFunc(s.Aliases, func(id string) bool { return heard[id] }) {
			continue
		}
		r := row{id: s.ID, name: s.Name}
		for _, other := range radio.Stations {
			plays := tastes[other.ID]
			for _, alias := range other.Aliases {
				plays += tastes[alias]
			}
			if plays == 0 {
				continue
			}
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
		}
		slices.Sort(r.reasons)
		r.reasons = slices.Compact(r.reasons)
		if r.score > 0 {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b row) int { return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.id, b.id)) })
	for _, r := range rows[:min(10, len(rows))] {
		fmt.Fprintf(out, "%s · %q · %s\n", r.id, r.name, strings.Join(r.reasons, ", "))
	}
	if len(rows) == 0 {
		_, err = fmt.Fprintln(out, "No unheard related stations from the last 30 days of qualified listens.")
	}
	return err
}
