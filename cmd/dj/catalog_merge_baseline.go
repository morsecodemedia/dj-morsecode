package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type catalogBaseline map[string]radio.Station

func catalogBaselinePath(origin string) (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "catalog-baselines", fmt.Sprintf("%x.json", sha256.Sum256([]byte(origin)))), err
}

func stationFields(station radio.Station) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(station)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	err = json.Unmarshal(data, &fields)
	return fields, err
}

// mergeCatalogStation applies upstream-only edits and retains local values
// when a value changed on both sides of the baseline.
func mergeCatalogStation(local, baseline, upstream radio.Station, known bool) (radio.Station, []string, error) {
	old, err := stationFields(local)
	if err != nil {
		return local, nil, err
	}
	base, err := stationFields(baseline)
	if err != nil {
		return local, nil, err
	}
	next, err := stationFields(upstream)
	if err != nil {
		return local, nil, err
	}
	keys := slices.Sorted(maps.Keys(old))
	keys = append(keys, slices.Sorted(maps.Keys(next))...)
	slices.Sort(keys)
	var conflicts []string
	for _, field := range slices.Compact(keys) {
		if field == "id" || field == "aliases" || field == "feed_item_id" || field == "imported_from" {
			continue
		}
		if bytes.Equal(old[field], next[field]) || known && bytes.Equal(next[field], base[field]) {
			continue
		}
		if !known || !bytes.Equal(old[field], base[field]) {
			conflicts = append(conflicts, field)
			continue
		}
		if value, ok := next[field]; ok {
			old[field] = value
		} else {
			delete(old, field)
		}
	}
	data, err := json.Marshal(old)
	if err != nil {
		return local, nil, err
	}
	var result radio.Station
	err = json.Unmarshal(data, &result)
	return result, conflicts, err
}
