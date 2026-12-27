package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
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
	printed := false
	for _, station := range stations {
		if len(ids) > 0 && !slices.Contains(ids, station.ID) {
			continue
		}
		for _, field := range slices.Sorted(maps.Keys(station.ClassificationEvidence)) {
			facts := station.ClassificationEvidence[field]
			for _, fact := range facts {
				date, err := time.Parse(time.DateOnly, fact.VerifiedOn)
				status := "recent"
				switch {
				case field == "genre" && !strings.EqualFold(station.Genre, fact.Value):
					status = "different from current genre"
				case err != nil:
					status = "undated"
				case date.Before(cutoff):
					status = "stale"
				}
				if len(ids) == 0 && status == "recent" {
					continue
				}
				printed = true
				fmt.Fprintf(out, "%s · %s %s · %s · %s · %s\n", station.ID, field, ui.PlainLine(fact.Value),
					ui.PlainLine(fact.Source), ui.PlainLine(fact.VerifiedOn), status)
			}
		}
	}
	if !printed {
		fmt.Fprintln(out, "No matching station evidence to review.")
	}
	return nil
}
