package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationCollection struct {
	Name     string
	IDs      []string
	Evidence map[string][]string `json:",omitempty"`
}

func (c stationCollection) key() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(c.Name))))
}

type stationCollectionsView struct {
	Open, Editing, Naming, Searching bool
	Dir, Input, Status, Query        string
	Index, StationIndex              int
	Items                            []stationCollection
	Draft                            stationCollection
}

func stationCollectionsDir() (string, error) {
	root, err := os.UserConfigDir()
	return filepath.Join(root, "dj-morsecode", "station-collections"), err
}

func readStationCollections(dir string) ([]stationCollection, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []stationCollection
	for _, file := range files {
		if !file.Type().IsRegular() || filepath.Ext(file.Name()) != ".json" {
			continue
		}
		info, err := file.Info()
		if err != nil || info.Size() > 256<<10 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		var c stationCollection
		if err == nil && json.Unmarshal(data, &c) == nil && validQueueName(c.Name) && c.key()+".json" == file.Name() {
			result = append(result, c)
		}
	}
	slices.SortFunc(result, func(a, b stationCollection) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return result, nil
}

func (m model) openStationCollections() model {
	m = m.leaveCommandMode()
	m.StationCollections = stationCollectionsView{Open: true}
	dir, err := stationCollectionsDir()
	if err == nil {
		m.StationCollections.Dir = dir
		m.StationCollections.Items, err = readStationCollections(dir)
	}
	if err != nil {
		m.StationCollections.Status = err.Error()
	}
	return m
}

func (v stationCollectionsView) stations() []radio.Station {
	var stations []radio.Station
	for _, station := range radio.Stations {
		if matchesDiscovery(v.Query, station.Name, station.ID, station.Genre, strings.Join(station.Tags, " ")) {
			stations = append(stations, station)
		}
	}
	slices.SortFunc(stations, func(a, b radio.Station) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return stations
}

func (m model) updateStationCollections(key tea.KeyMsg) model {
	v := &m.StationCollections
	switch {
	case v.Naming || v.Searching:
		switch key.String() {
		case "esc":
			v.Naming, v.Searching = false, false
		case "enter":
			if v.Searching {
				v.Searching, v.Query, v.StationIndex = false, strings.TrimSpace(v.Input), 0
				return m
			}
			name := cleanStationName(v.Input)
			if !validQueueName(name) {
				v.Status = "Use a name between 1 and 100 characters."
				return m
			}
			c := stationCollection{Name: name}
			if slices.ContainsFunc(v.Items, func(old stationCollection) bool { return old.key() == c.key() }) {
				v.Status = "A collection already uses that name."
				return m
			}
			v.Naming, v.Editing, v.StationIndex, v.Draft, v.Query, v.Status = false, true, 0, c, "", ""
		default:
			v.Input = editLine(v.Input, key)
		}
	case v.Editing:
		stations := v.stations()
		switch key.String() {
		case "esc":
			v.Editing = false
		case "/":
			v.Searching, v.Input = true, v.Query
		case "up", "k":
			v.StationIndex = max(0, v.StationIndex-1)
		case "down", "j":
			v.StationIndex = min(v.StationIndex+1, max(0, len(stations)-1))
		case " ":
			if len(stations) > 0 {
				id := stations[v.StationIndex].ID
				if i := slices.Index(v.Draft.IDs, id); i >= 0 {
					v.Draft.IDs = slices.Delete(v.Draft.IDs, i, i+1)
				} else {
					v.Draft.IDs = append(v.Draft.IDs, id)
				}
			}
		case "s":
			if len(v.Draft.IDs) == 0 {
				v.Status = "Select at least one station."
				return m
			}
			err := m.saveStationCollection(v.Draft)
			if err != nil {
				v.Status = err.Error()
				return m
			}
			return m.openStationCollections()
		}
	default:
		switch key.String() {
		case "esc":
			v.Open = false
		case "a":
			if v.Dir != "" {
				v.Naming, v.Input, v.Status = true, "", ""
			}
		case "up", "k":
			v.Index = max(0, v.Index-1)
		case "down", "j":
			v.Index = min(v.Index+1, max(0, len(v.Items)-1))
		case "e", "enter":
			if len(v.Items) == 0 {
				return m
			}
			c := v.Items[v.Index]
			if key.String() == "e" {
				c.IDs = slices.Clone(c.IDs)
				v.Draft, v.Editing, v.StationIndex, v.Query = c, true, 0, ""
				return m
			}
			intent := radio.Intent{Type: radio.IntentCollection, ID: c.key(), Name: c.Name, Criteria: radio.Criteria{StationIDs: slices.Clone(c.IDs)}}
			next := m.startIntent(intent, "")
			if next.PendingEntryID != 0 {
				next.StationCollections.Open = false
			} else {
				next.StationCollections.Status = next.PlaybackStatus
			}
			return next
		}
	}
	return m
}

func (m model) saveStationCollection(c stationCollection) error {
	dir := m.StationCollections.Dir
	path := filepath.Join(dir, c.key()+".json")
	original := m.StationCollections.Items
	i := slices.IndexFunc(original, func(item stationCollection) bool { return item.key() == c.key() })
	if i < 0 {
		return writeStateJSON(path, c, false)
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	data, err := remote.ReadLimit(file, 256<<10)
	file.Close()
	var current stationCollection
	if err != nil || json.Unmarshal(data, &current) != nil || current.Name != original[i].Name || !slices.Equal(current.IDs, original[i].IDs) {
		return errors.New("collection changed during editing; reopen it")
	}
	return saveStateJSON(path, c)
}

func (m model) renderStationCollections() string {
	v := m.StationCollections
	footer := "a new • e edit • enter tune • ↑/↓ select • esc"
	var rows []string
	switch {
	case v.Naming || v.Searching:
		footer = "enter apply • esc cancel"
		rows = append(rows, v.Input+"▏")
	case v.Editing:
		footer = "/ search • space select • s save • ↑/↓ move • esc"
		rows = append(rows, fmt.Sprintf("%s · %d selected", v.Draft.Name, len(v.Draft.IDs)))
		stations := v.stations()
		count := m.visibleListRows(footer, 2)
		start := min(max(0, v.StationIndex-count/2), max(0, len(stations)-count))
		for i, station := range stations[start:min(start+count, len(stations))] {
			label := "○ " + station.Name
			if slices.Contains(v.Draft.IDs, station.ID) {
				label = "✓ " + station.Name
			}
			if start+i == v.StationIndex {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	default:
		if len(v.Items) == 0 {
			rows = append(rows, "No station collections.")
		}
		count := m.visibleListRows(footer, 1)
		start := min(max(0, v.Index-count/2), max(0, len(v.Items)-count))
		for i, c := range v.Items[start:min(start+count, len(v.Items))] {
			label := fmt.Sprintf("%s · %d stations", c.Name, len(c.IDs))
			if start+i == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("STATION COLLECTIONS", rows, m.Width, footer)
}
