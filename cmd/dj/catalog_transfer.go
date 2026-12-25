package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type portableCatalog struct {
	Version  int
	Stations []radio.Station
}

func exportCatalog(path string) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.ManagedStations()
	for _, station := range stations {
		if err := transferableStation(station); err != nil {
			return err
		}
	}
	file, err := stateFile(path)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return finishStateExport(file, encoder.Encode(portableCatalog{Version: 1, Stations: stations}))
}

func transferableStation(station radio.Station) error {
	if err := radio.ValidateStation(station); err != nil {
		return err
	}
	addresses := slices.Concat([]string{station.StreamURL, station.Homepage}, station.BackupURLs, slices.Collect(maps.Keys(station.EndpointMetadata)))
	if address, err := radio.ParseStreamURL(station.ImportedFrom); err == nil {
		addresses = append(addresses, address.String())
	}
	for _, address := range addresses {
		if address == "" {
			continue
		}
		if _, err := remote.URL(address, nil); err != nil {
			return fmt.Errorf("station %q contains an invalid or credential-bearing URL", station.ID)
		}
	}
	return nil
}

func importCatalog(path string, input io.Reader, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 8<<20)
	if err != nil {
		return err
	}
	var document portableCatalog
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil || document.Version != 1 || decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("invalid or unsupported portable station catalog")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	byID := make(map[string]radio.Station)
	streams := make(map[string][]string)
	for _, station := range catalog.Stations() {
		byID[station.ID] = station
		if address, err := radio.ParseStreamURL(station.StreamURL); err == nil {
			streams[address.String()] = append(streams[address.String()], station.ID)
		}
	}
	var updates []radio.Station
	seen := make(map[string]bool)
	for _, station := range document.Stations {
		if seen[station.ID] {
			return fmt.Errorf("repeated station ID %q in import", station.ID)
		}
		seen[station.ID] = true
		if err := transferableStation(station); err != nil {
			return err
		}
		old, exists := byID[station.ID]
		if exists && reflect.DeepEqual(old, station) {
			continue
		}
		address, err := radio.ParseStreamURL(station.StreamURL)
		if err != nil {
			return fmt.Errorf("station %q: %w", station.ID, err)
		}
		if ids := streams[address.String()]; slices.ContainsFunc(ids, func(id string) bool { return id != station.ID }) {
			fmt.Fprintf(out, "Skipped %q [%s], stream already assigned to %v.\n", station.Name, station.ID, ids)
			continue
		}
		streams[address.String()] = append(streams[address.String()], station.ID)
		if exists {
			fmt.Fprintf(out, "Update %q [%s]\n", old.Name, old.ID)
			if err := showCatalogChanges(out, old, station); err != nil {
				return err
			}
		} else {
			fmt.Fprintf(out, "Add %q [%s], %q\n", station.Name, station.ID, station.StreamURL)
			if err := showCatalogChanges(out, radio.Station{ID: station.ID, Name: station.Name, StreamURL: station.StreamURL}, station); err != nil {
				return err
			}
		}
		updates = append(updates, station)
	}
	if len(updates) == 0 {
		_, err := fmt.Fprintln(out, "No catalog changes to import.")
		return err
	}
	if approved, err := confirmTransfer(input, out); err != nil || !approved {
		return err
	}
	if err := saveRecovery("before catalog import"); err != nil {
		return err
	}
	if err := catalog.MergeStations(updates); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Saved %d stations. Relaunch to apply changes.\n", len(updates))
	return err
}

func showCatalogChanges(out io.Writer, old, new radio.Station) error {
	fields := func(station radio.Station) (map[string]json.RawMessage, error) {
		data, err := json.Marshal(station)
		if err != nil {
			return nil, err
		}
		var result map[string]json.RawMessage
		err = json.Unmarshal(data, &result)
		return result, err
	}
	before, err := fields(old)
	if err != nil {
		return err
	}
	after, err := fields(new)
	if err != nil {
		return err
	}
	keys := slices.Sorted(maps.Keys(before))
	keys = append(keys, slices.Sorted(maps.Keys(after))...)
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		if !bytes.Equal(before[key], after[key]) {
			if _, err := fmt.Fprintf(out, "  %s: %s → %s\n", key, jsonField(before[key]), jsonField(after[key])); err != nil {
				return err
			}
		}
	}
	return nil
}

func jsonField(value json.RawMessage) string {
	if len(value) == 0 {
		return "(unset)"
	}
	return string(value)
}
