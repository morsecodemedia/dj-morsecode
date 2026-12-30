package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func reviewBatchStationEvidence(ids []string, input io.Reader, out io.Writer) error {
	planPath := ""
	if len(ids) >= 2 && ids[0] == "--plan" {
		planPath, ids = ids[1], ids[2:]
	}
	if len(ids) == 0 || len(ids) > 20 {
		return fmt.Errorf("choose 1–20 station IDs")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	tags, moods := stationVocabulary(stations)
	var genres, contexts []string
	for _, station := range stations {
		genres = append(genres, station.Genre)
		contexts = append(contexts, station.Contexts...)
	}
	sink := observation.OpenUserListeningSink()
	scanner := bufio.NewScanner(input)
	var edits []radio.StationEdit
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		i := slices.IndexFunc(stations, func(s radio.Station) bool { return s.ID == id })
		if i < 0 {
			return fmt.Errorf("unknown station %q", id)
		}
		before := stations[i]
		var evidence []stationEvidence
		if before.Homepage != "" {
			page, _ := inspectStationHomepage(before.Homepage, "")
			evidence = append(evidence, page...)
		}
		if address := guideScheduleURL(before); address != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			schedule, err := fetchStationSchedule(ctx, address)
			cancel()
			if err == nil && schedule.CachedAt.IsZero() {
				for _, p := range schedule.Programs[:min(8, len(schedule.Programs))] {
					if p.Cancelled {
						continue
					}
					evidence = append(evidence, stationEvidence{"Publisher schedule", p.Title + " " + p.Description})
				}
			}
		}
		artists := make(map[string]int)
		for _, listen := range sink.RadioListens() {
			if listen.StationID == id && listen.RecordingID != "" && listen.Artist != "" &&
				listen.PlayedAt.After(time.Now().AddDate(0, -3, 0)) {
				artists[listen.Artist]++
			}
		}
		for _, artist := range slices.Sorted(maps.Keys(artists)) {
			if artists[artist] >= 2 {
				fmt.Fprintf(out, "%s · recent qualified listens · %s (%d)\n", before.Name, ui.PlainLine(artist), artists[artist])
			}
		}
		after := applyBatchEvidence(before, evidence, tags, moods, contexts, genres, scanner, out)
		edits = append(edits, radio.StationEdit{Before: before, After: after})
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if planPath != "" {
		return writeCatalogEvidencePlan(planPath, stations, edits)
	}
	fmt.Fprintln(out, "Type yes to save the reviewed station fields.")
	if !scanner.Scan() || !strings.EqualFold(strings.TrimSpace(scanner.Text()), "yes") {
		return scanner.Err()
	}
	if err := saveRecovery("before station evidence review"); err != nil {
		return err
	}
	return catalog.EditStations(edits)
}

func applyBatchEvidence(station radio.Station, evidence []stationEvidence, tags, moods, contexts, genres []string, input *bufio.Scanner, out io.Writer) radio.Station {
	next := station
	next.ClassificationEvidence = maps.Clone(station.ClassificationEvidence)
	today := time.Now().UTC().Format(time.DateOnly)
	for _, field := range []struct {
		name       string
		current    *[]string
		vocabulary []string
	}{{"tags", &next.Tags, tags}, {"moods", &next.Moods, moods}, {"contexts", &next.Contexts, contexts}, {"genre", nil, genres}} {
		seen := make(map[string]bool)
		for _, item := range evidence {
			// Existing artist names can support a station review, but should
			// not be interpreted as a genre or mood (e.g. a band named "Air").
			if item.source == "Qualified recording history" {
				continue
			}
			for _, term := range termsInEvidence(item.text, field.vocabulary) {
				key := strings.ToLower(term) + "\x00" + item.source
				if seen[key] {
					continue
				}
				seen[key] = true
				equalValue := func(value string) bool { return strings.EqualFold(value, term) }
				entries := next.ClassificationEvidence[field.name]
				position := slices.IndexFunc(entries, func(fact radio.FieldEvidence) bool {
					return equalValue(fact.Value) && fact.Source == item.source
				})
				verb := "add"
				if field.current == nil {
					verb = "set"
					if equalValue(next.Genre) {
						verb = "verify"
					}
				} else if slices.ContainsFunc(*field.current, equalValue) {
					verb = "verify"
				}
				text := cleanStationName(item.text)
				if verb == "verify" && position >= 0 && entries[position].VerifiedOn == today && entries[position].Text == text {
					continue
				}
				fmt.Fprintf(out, "%s · %s %s %q from %s? [y/N]\n", station.Name, verb, field.name, term, item.source)
				if !input.Scan() {
					return next
				}
				if !strings.EqualFold(strings.TrimSpace(input.Text()), "y") {
					continue
				}
				if verb == "set" {
					next.Genre = term
					entries = slices.DeleteFunc(slices.Clone(entries), func(fact radio.FieldEvidence) bool { return !equalValue(fact.Value) })
					position = slices.IndexFunc(entries, func(fact radio.FieldEvidence) bool { return fact.Source == item.source })
				} else if verb == "add" {
					*field.current = append(slices.Clone(*field.current), term)
				}
				fact := radio.FieldEvidence{Value: term, Source: item.source, Text: text, VerifiedOn: today}
				if position >= 0 {
					entries = slices.Clone(entries)
					entries[position] = fact
				} else {
					entries = append(slices.Clone(entries), fact)
				}
				if next.ClassificationEvidence == nil {
					next.ClassificationEvidence = make(map[string][]radio.FieldEvidence)
				}
				next.ClassificationEvidence[field.name] = entries
			}
		}
	}
	return next
}

func directoryCoverage(field, query string, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	var counts = make(map[string]int)
	inCatalog := make(map[string]string)
	for _, station := range catalog.Stations() {
		for _, endpoint := range station.Endpoints(radio.StreamPreference{}) {
			inCatalog[directoryStreamKey(endpoint)] = station.Name
		}
	}
	result, err := searchAllDirectories(ctx, field, query)
	if err != nil {
		return err
	}
	missing := 0
	for _, station := range result.Stations {
		for _, provider := range append([]string{station.Source}, station.OtherSources...) {
			counts[provider]++
		}
		if inCatalog[directoryStreamKey(station.URL)] == "" {
			missing++
			fmt.Fprintf(out, "New to this catalog · %s · %s\n", ui.PlainLine(station.Name), station.sources())
		}
	}
	fmt.Fprintf(out, "%d unique directory results · %d absent from the local catalog\n", len(result.Stations), missing)
	for _, provider := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(out, "%s · %d results\n", provider, counts[provider])
	}
	if result.Notice != "" {
		fmt.Fprintln(out, result.Notice)
	}
	return nil
}

type portableStationCollection struct {
	Version    int
	Collection stationCollection
	Stations   []radio.Station
}

func exportStationCollection(name, path string) error {
	dir, err := stationCollectionsDir()
	if err != nil {
		return err
	}
	items, err := readStationCollections(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(items, func(c stationCollection) bool { return strings.EqualFold(c.Name, name) })
	if i < 0 {
		return fmt.Errorf("unknown collection %q", name)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	result := portableStationCollection{Version: 1, Collection: items[i]}
	for _, station := range catalog.Stations() {
		if slices.Contains(result.Collection.IDs, station.ID) && transferableStation(station) == nil {
			result.Stations = append(result.Stations, station)
		}
	}
	file, err := stateFile(path)
	if err != nil {
		return err
	}
	return finishStateExport(file, json.NewEncoder(file).Encode(result))
}

func importStationCollection(path string, input io.Reader, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 4<<20)
	if err != nil {
		return err
	}
	var incoming portableStationCollection
	if json.Unmarshal(data, &incoming) != nil || incoming.Version != 1 || !validQueueName(incoming.Collection.Name) {
		return fmt.Errorf("invalid station collection export")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	local := catalog.Stations()
	var ids []string
	var missing []radio.Station
	seen := make(map[string]bool)
	for _, id := range incoming.Collection.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if i := slices.IndexFunc(local, func(s radio.Station) bool { return s.ID == id || slices.Contains(s.Aliases, id) }); i >= 0 {
			if !slices.Contains(ids, local[i].ID) {
				ids = append(ids, local[i].ID)
			}
			fmt.Fprintf(out, "Resolves locally · %s\n", ui.PlainLine(local[i].Name))
		} else {
			i := slices.IndexFunc(incoming.Stations, func(s radio.Station) bool { return s.ID == id })
			if i >= 0 && transferableStation(incoming.Stations[i]) == nil {
				station := incoming.Stations[i]
				missing = append(missing, station)
				ids = append(ids, station.ID)
				fmt.Fprintf(out, "Add to local catalog · %s [%s]\n", ui.PlainLine(station.Name), station.ID)
			} else {
				fmt.Fprintf(out, "Station unavailable · %s\n", ui.PlainLine(id))
			}
		}
	}
	if len(ids) == 0 {
		return fmt.Errorf("no stations in this collection can be imported")
	}
	approved, err := confirmTransfer(input, out)
	if err != nil || !approved {
		return err
	}
	dir, err := stationCollectionsDir()
	if err != nil {
		return err
	}
	next := stationCollection{Name: incoming.Collection.Name, IDs: ids}
	target := filepath.Join(dir, next.key()+".json")
	return withStateLock(target, func() error {
		if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
			if err == nil {
				return fmt.Errorf("station collection %q already exists", next.Name)
			}
			return err
		}
		if len(missing) > 0 {
			if err := saveRecovery("before collection import"); err != nil {
				return err
			}
			if err := catalog.Add(missing); err != nil {
				return err
			}
		}
		return writeStateJSON(target, next, false)
	})
}

type catalogMaintenanceView struct {
	Open  bool
	Index int
	Rows  []catalogMaintenanceRow
}

type catalogMaintenanceRow struct{ StationID, Label string }

func (m model) openCatalogMaintenance() model {
	m = m.leaveCommandMode()
	v := catalogMaintenanceView{Open: true}
	for _, warning := range m.stationHealthWarnings() {
		v.Rows = append(v.Rows, catalogMaintenanceRow{warning.StationID, fmt.Sprintf("Endpoint repair · %s · %d failed attempts", warning.StationID, warning.Failures)})
	}
	seen := make(map[string]radio.Station)
	for _, station := range radio.Stations {
		for _, field := range slices.Sorted(maps.Keys(station.ClassificationEvidence)) {
			var latest string
			var sources []string
			for _, fact := range station.ClassificationEvidence[field] {
				latest = max(latest, fact.VerifiedOn)
				if !slices.Contains(sources, fact.Source) {
					sources = append(sources, fact.Source)
				}
			}
			if len(sources) > 0 && latest < time.Now().AddDate(0, -6, 0).Format(time.DateOnly) {
				if latest == "" {
					latest = "date unknown"
				}
				v.Rows = append(v.Rows, catalogMaintenanceRow{station.ID, "Evidence review · " + station.Name + " · " + field + " · " + latest + " · " + strings.Join(sources, ", ")})
			}
		}
		for _, address := range station.Endpoints(radio.StreamPreference{}) {
			key := directoryStreamKey(address)
			if prior, ok := seen[key]; ok && prior.ID != station.ID && key != "" {
				v.Rows = append(v.Rows, catalogMaintenanceRow{station.ID, "Duplicate endpoint · " + station.Name + " / " + prior.Name})
			}
			seen[key] = station
		}
		if address := guideScheduleURL(station); address != "" {
			path, _ := scheduleCachePath(address, false)
			cached, _ := readOptionalJSON[cachedRadioSchedule](path)
			if !cached.Checked.IsZero() && time.Since(cached.Checked) > 24*time.Hour {
				v.Rows = append(v.Rows, catalogMaintenanceRow{station.ID, "Schedule needs refresh · " + station.Name})
			}
		}
	}
	for id, fields := range m.CatalogConflicts {
		v.Rows = append(v.Rows, catalogMaintenanceRow{id, "Publisher conflict · " + id + " · " + strings.Join(fields, ", ")})
	}
	m.CatalogMaintenance = v
	return m
}

func (m model) updateCatalogMaintenance(key string) (tea.Model, tea.Cmd) {
	v := &m.CatalogMaintenance
	switch key {
	case "esc":
		v.Open = false
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Rows)-1))
	case "r":
		m = m.openCatalogMaintenance()
	case "enter":
		if len(v.Rows) > 0 {
			row := v.Rows[v.Index]
			v.Open = false
			if strings.HasPrefix(row.Label, "Schedule") {
				return m.openRadioShowGuide()
			}
			return m.openStationEditor(row.StationID), nil
		}
	}
	return m, nil
}

func (m model) renderCatalogMaintenance() string {
	v := m.CatalogMaintenance
	const footer = "↑↓ item • ↵ review • r refresh • esc"
	var rows []string
	if len(v.Rows) == 0 {
		rows = append(rows, "No catalog maintenance items found.")
	}
	count := m.visibleListRows(footer, 0)
	start := min(max(0, v.Index-count/2), max(0, len(v.Rows)-count))
	for i, item := range v.Rows[start:min(len(v.Rows), start+count)] {
		row := item.Label
		if i+start == v.Index {
			row = "▶ " + row
		}
		rows = append(rows, row)
	}
	return ui.RenderWrappedControls("CATALOG MAINTENANCE", rows, m.Width, footer)
}
