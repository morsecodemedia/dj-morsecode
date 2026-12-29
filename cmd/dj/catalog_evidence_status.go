package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func reportCatalogEvidence(ids []string, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	for _, id := range ids {
		if !slices.ContainsFunc(stations, func(station radio.Station) bool { return station.ID == id }) {
			return fmt.Errorf("unknown station %q", id)
		}
	}
	cutoff := time.Now().UTC().AddDate(0, -6, 0)
	if len(ids) == 0 {
		return writeCatalogEvidencePriority(stations, cutoff, out)
	}
	printed := false
	for _, station := range stations {
		if !slices.Contains(ids, station.ID) {
			continue
		}
		for _, field := range slices.Sorted(maps.Keys(station.ClassificationEvidence)) {
			for _, fact := range station.ClassificationEvidence[field] {
				printed = true
				if _, err := fmt.Fprintf(out, "%s · %s %s · %s · %s · %s\n", station.ID, field, ui.PlainLine(fact.Value),
					ui.PlainLine(fact.Source), ui.PlainLine(fact.VerifiedOn), catalogFactStatus(station, field, fact, cutoff)); err != nil {
					return err
				}
			}
		}
	}
	if !printed {
		_, err := fmt.Fprintln(out, "No matching station evidence to review.")
		return err
	}
	return nil
}

func catalogFactStatus(station radio.Station, field string, fact radio.FieldEvidence, cutoff time.Time) string {
	var current []string
	switch field {
	case "name":
		current = []string{station.Name}
	case "genre":
		current = []string{station.Genre}
	case "energy":
		current = []string{strconv.Itoa(station.Energy)}
	case "tags":
		current = station.Tags
	case "moods":
		current = station.Moods
	case "contexts":
		current = station.Contexts
	}
	switch field {
	case "name", "genre", "energy", "tags", "moods", "contexts":
		if !slices.ContainsFunc(current, func(value string) bool {
			return strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(fact.Value))
		}) {
			return "conflicting"
		}
	}
	date, err := time.Parse(time.DateOnly, fact.VerifiedOn)
	if err != nil {
		return "undated"
	}
	if date.Before(cutoff) {
		return "stale"
	}
	return "recent"
}

type catalogEvidencePriority struct {
	ID, Name                    string
	Conflicting, Stale, Undated int
}

func writeCatalogEvidencePriority(stations []radio.Station, cutoff time.Time, out io.Writer) error {
	var rows []catalogEvidencePriority
	for _, station := range stations {
		row := catalogEvidencePriority{ID: station.ID, Name: station.Name}
		for field, facts := range station.ClassificationEvidence {
			for _, fact := range facts {
				switch catalogFactStatus(station, field, fact, cutoff) {
				case "conflicting":
					row.Conflicting++
				case "stale":
					row.Stale++
				case "undated":
					row.Undated++
				}
			}
		}
		if row.Conflicting+row.Stale+row.Undated > 0 {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "No matching station evidence to review.")
		return err
	}
	slices.SortFunc(rows, func(a, b catalogEvidencePriority) int {
		return cmp.Or(cmp.Compare(b.Conflicting, a.Conflicting), cmp.Compare(b.Stale, a.Stale), cmp.Compare(b.Undated, a.Undated), cmp.Compare(a.ID, b.ID))
	})
	for _, row := range rows {
		if _, err := fmt.Fprintf(out, "%s · %s · %d conflicting · %d stale · %d undated\n", ui.PlainLine(row.ID), ui.PlainLine(row.Name), row.Conflicting, row.Stale, row.Undated); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(out, "Use dj catalog-evidence-status STATION_ID for field details or dj catalog-evidence STATION_ID to review refresh proposals.")
	return err
}
