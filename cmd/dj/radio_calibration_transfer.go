package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type calibrationTransfer struct {
	Version  int
	Stations map[string]map[string]endpointCorrection
	History  map[string][]endpointCalibrationEdit
}

var errNoCalibrationMatches = errors.New("no matching station endpoints")

func transferCalibration(path string, in io.Reader, out io.Writer) error {
	config, err := appConfigPath(radioEndpointOffsetsFile)
	if err != nil {
		return err
	}
	offsets, err := readOptionalJSON[map[string]int64](config)
	if err != nil {
		return err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	historyPath, err := appConfigPath(radioCalibrationHistoryFile)
	if err != nil {
		return err
	}
	history, err := readOptionalJSON[map[string][]endpointCalibrationEdit](historyPath)
	if err != nil {
		return err
	}
	if in == nil {
		data := calibrationTransfer{Version: 1, Stations: make(map[string]map[string]endpointCorrection), History: make(map[string][]endpointCalibrationEdit)}
		for _, station := range catalog.Stations() {
			for _, address := range station.Endpoints(radio.StreamPreference{}) {
				key := radioEndpointKey(station.ID, address)
				value := correctionAt(offsets, key)
				if !value.Present && len(history[key]) == 0 {
					continue
				}
				if data.Stations[station.ID] == nil {
					data.Stations[station.ID] = make(map[string]endpointCorrection)
				}
				data.Stations[station.ID][key] = value
				data.History[key] = history[key]
			}
		}
		file, err := stateFile(path)
		if err != nil {
			return err
		}
		return finishStateExport(file, json.NewEncoder(file).Encode(data))
	}
	data, err := readOfflineAuditFile[calibrationTransfer](path, 4<<20)
	if err != nil {
		return err
	}
	if data.Version != 1 {
		return fmt.Errorf("unsupported calibration export version")
	}
	approved := map[string]endpointCorrection{}
	stations := catalog.Stations()
	for id, entries := range data.Stations {
		i := slices.IndexFunc(stations, func(s radio.Station) bool { return s.ID == id })
		if i < 0 {
			fmt.Fprintf(out, "%q · no matching station\n", id)
			continue
		}
		for j, address := range stations[i].Endpoints(radio.StreamPreference{}) {
			key := radioEndpointKey(id, address)
			value, ok := entries[key]
			if !ok {
				continue
			}
			if value.Present && (value.Milliseconds < -maxRadioLyricOffsetMS || value.Milliseconds > maxRadioLyricOffsetMS) {
				return fmt.Errorf("out-of-range correction")
			}
			approved[key] = value
			fmt.Fprintf(out, "%q · endpoint %d · %+d ms · override %t · %d historical changes\n", id, j+1, value.Milliseconds, value.Present, len(data.History[key]))
		}
	}
	if len(approved) == 0 {
		return errNoCalibrationMatches
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(config, func() error {
		latest, err := readOptionalJSON[map[string]int64](config)
		if err != nil {
			return err
		}
		updated := maps.Clone(latest)
		if updated == nil {
			updated = make(map[string]int64)
		}
		for key, value := range approved {
			if correctionAt(latest, key) != correctionAt(offsets, key) {
				return errStateChanged
			}
			if value.Present {
				updated[key] = value.Milliseconds
			} else {
				delete(updated, key)
			}
		}

		current, err := readOptionalJSON[map[string][]endpointCalibrationEdit](historyPath)
		if err != nil {
			return err
		}
		if current == nil {
			current = make(map[string][]endpointCalibrationEdit)
		}
		for key := range approved {
			var merged []endpointCalibrationEdit
			for _, entry := range data.History[key] {
				valid := func(v endpointCorrection) bool {
					return !v.Present || v.Milliseconds >= -maxRadioLyricOffsetMS && v.Milliseconds <= maxRadioLyricOffsetMS
				}
				if valid(entry.Before) && valid(entry.After) && entry.Marks >= 0 && entry.Spread >= 0 && !slices.Contains(current[key], entry) {
					merged = append(merged, entry)
				}
			}
			merged = append(merged, current[key]...)
			if before, after := correctionAt(latest, key), approved[key]; before != after {
				merged = append(merged, endpointCalibrationEdit{At: time.Now().UTC(), Before: before, After: after})
			}
			current[key] = merged[max(0, len(merged)-50):]
		}
		if err := saveStateJSON(config, updated); err != nil {
			return err
		}
		if err := saveStateJSON(historyPath, current); err != nil {
			return errors.Join(err, saveStateJSON(config, latest))
		}
		return nil
	})
}
