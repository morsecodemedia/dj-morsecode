package main

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type catalogConflictSource struct {
	Source, ObservedOn, Name, Genre, StreamURL string
	Tags, Moods, Contexts                      []string
}

func reviewCatalogConflicts(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf("use catalog-conflicts STATION_ID SOURCES.json")
	}
	sources, err := readOfflineAuditFile[[]catalogConflictSource](args[1], 128<<10)
	if err != nil {
		return err
	}
	if len(sources) < 2 || len(sources) > 12 {
		return fmt.Errorf("provide 2–12 directory or publisher sources")
	}
	for _, source := range sources {
		if strings.TrimSpace(source.Source) == "" || len(source.Source) > 120 {
			return fmt.Errorf("each candidate needs a source label")
		}
		if _, err := time.Parse(time.DateOnly, source.ObservedOn); err != nil {
			return fmt.Errorf("use YYYY-MM-DD observation dates")
		}
		if source.StreamURL != "" {
			u, err := radio.ParseStreamURL(source.StreamURL)
			if err != nil || u.User != nil {
				return fmt.Errorf("invalid candidate stream URL")
			}
		}
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	i := slices.IndexFunc(stations, func(s radio.Station) bool { return s.ID == args[0] })
	if i < 0 {
		return fmt.Errorf("unknown station ID")
	}
	before := stations[i]
	after := before
	after.ClassificationEvidence = maps.Clone(before.ClassificationEvidence)
	if after.ClassificationEvidence == nil {
		after.ClassificationEvidence = make(map[string][]radio.FieldEvidence)
	}
	input := bufio.NewScanner(in)
	changed := false
	for _, field := range []struct {
		name   string
		prior  []string
		value  func(catalogConflictSource) []string
		assign func([]string)
	}{
		{"name", []string{before.Name}, func(c catalogConflictSource) []string { return []string{c.Name} }, func(v []string) { after.Name = v[0] }},
		{"genre", []string{before.Genre}, func(c catalogConflictSource) []string { return []string{c.Genre} }, func(v []string) { after.Genre = v[0] }},
		{"tags", before.Tags, func(c catalogConflictSource) []string { return c.Tags }, func(v []string) { after.Tags = v }},
		{"moods", before.Moods, func(c catalogConflictSource) []string { return c.Moods }, func(v []string) { after.Moods = v }},
		{"contexts", before.Contexts, func(c catalogConflictSource) []string { return c.Contexts }, func(v []string) { after.Contexts = v }},
		{"stream", []string{before.StreamURL}, func(c catalogConflictSource) []string { return []string{c.StreamURL} }, func(v []string) {
			after.StreamURL = v[0]
			after.BackupURLs = slices.DeleteFunc(slices.Clone(before.BackupURLs), func(url string) bool { return url == v[0] })
			if !slices.Contains(after.BackupURLs, before.StreamURL) {
				after.BackupURLs = append(after.BackupURLs, before.StreamURL)
			}
		}},
	} {
		var choices []catalogConflictSource
		for _, candidate := range sources {
			value := field.value(candidate)
			if len(value) > 0 && strings.TrimSpace(value[0]) != "" && !slices.Equal(value, field.prior) {
				choices = append(choices, candidate)
			}
		}
		if len(choices) == 0 {
			continue
		}
		fmt.Fprintf(out, "%s differs from current catalog value %q\n", field.name, field.prior)
		for i, candidate := range choices {
			fmt.Fprintf(out, "  %d · %q · %q · observed %s\n", i+1, field.value(candidate), candidate.Source, candidate.ObservedOn)
		}
		fmt.Fprintln(out, "Choose a source number or press Enter to keep the current value.")
		if !input.Scan() {
			return input.Err()
		}
		selection := strings.TrimSpace(input.Text())
		if selection == "" {
			continue
		}
		number, err := strconv.Atoi(selection)
		if err != nil || number < 1 || number > len(choices) {
			return fmt.Errorf("invalid source selection")
		}
		chosen := choices[number-1]
		values := field.value(chosen)
		field.assign(values)
		if field.name != "stream" {
			var evidence []radio.FieldEvidence
			for _, value := range values {
				evidence = append(evidence, radio.FieldEvidence{Value: value, Source: chosen.Source, ObservedOn: chosen.ObservedOn,
					VerifiedOn: time.Now().UTC().Format(time.DateOnly), Reason: "Selected during directory and publisher conflict review."})
			}
			after.ClassificationEvidence[field.name] = evidence
		}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := radio.ValidateStation(after); err != nil {
		return err
	}
	fmt.Fprintln(out, "Type yes to apply the selected catalog fields.")
	if !input.Scan() || !strings.EqualFold(strings.TrimSpace(input.Text()), "yes") {
		return input.Err()
	}
	latest, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(latest.Stations(), stations) {
		return errStateChanged
	}
	return latest.EditStation(before, after)
}
