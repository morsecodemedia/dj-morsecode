package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationVariety struct {
	Customized   bool
	Recent, Bias int
}

var varietyBiases = []string{"Balanced", "Favor favorites", "Favor unfamiliar stations"}

func (v stationVariety) recent() int {
	if !v.Customized {
		return 3
	}
	return v.Recent
}

func stationVarietyPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "station-variety.json"), err
}

func loadStationVariety() (stationVariety, error) {
	var v stationVariety
	path, err := stationVarietyPath()
	if err != nil {
		return v, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return v, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	if err == nil && (v.Bias < 0 || v.Bias >= len(varietyBiases) || v.Recent < 0 || v.Recent > 20) {
		err = fmt.Errorf("invalid station variety settings")
	}
	if err != nil {
		return stationVariety{}, err
	}
	return v, nil
}

func (v stationVariety) boost(station radio.Station, prefs stationPreferences, heard map[string]bool) (int, string) {
	switch {
	case v.Bias == 1 && prefs.favorites.Contains(station.ID):
		return 6, "Your variety settings favored this favorite station."
	case v.Bias == 2 && !heard[station.ID]:
		return 6, "Your variety settings favored a station you haven’t tuned."
	}
	return 0, ""
}

func (m model) updateVariety(key string) model {
	v := m.StationVariety
	switch key {
	case "esc":
		m.VarietyOpen = false
	case "up", "down", "tab", "k", "j":
		m.VarietyField = 1 - m.VarietyField
	case "left", "right":
		delta := 1
		if key == "left" {
			delta = -1
		}
		if m.VarietyField == 0 {
			v.Recent = min(20, max(0, v.recent()+delta))
		} else {
			v.Recent = v.recent()
			v.Bias = (v.Bias + len(varietyBiases) + delta) % len(varietyBiases)
		}
		v.Customized = true
		path, err := stationVarietyPath()
		baseline := m.persistedProfile()
		if err == nil {
			err = saveReviewedPreference(path, loadStationVariety, baseline.Variety, v)
		}
		if err != nil {
			m.VarietyStatus = err.Error()
			return m
		}
		baseline.Variety = v
		m.setProfileBaseline(baseline)
		m.StationVariety, m.VarietyStatus = v, ""
	}
	return m
}

func (m model) renderVariety() string {
	v := m.StationVariety
	rows := []string{fmt.Sprintf("Recent stations to skip  %d", v.recent()), "Preference  " + varietyBiases[v.Bias]}
	rows[m.VarietyField] = "▶ " + rows[m.VarietyField]
	if m.VarietyStatus != "" {
		rows = append(rows, m.VarietyStatus)
	}
	return ui.RenderWrappedControls("DISCOVERY VARIETY", rows, m.Width, "↑/↓ select • ←/→ change and save • esc back")
}
