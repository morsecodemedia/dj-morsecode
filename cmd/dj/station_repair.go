package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationRepair struct {
	Catalog *radio.Catalog
	Station radio.Station
	Input   string
	URL     string
	Probe   stationProbe
	Status  string
	Testing bool
}

type repairProbeMsg struct {
	Request uint64
	URL     string
	Probe   stationProbe
	Err     error
}

func (m model) openStationRepair() model {
	warnings := m.stationHealthWarnings()
	if len(warnings) == 0 {
		return m
	}
	id := warnings[min(m.StationHealthIndex, len(warnings)-1)].StationID
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	stations := catalog.Stations()
	index := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == id })
	if index < 0 {
		m.PlaybackStatus = "This station is no longer in the catalog."
		return m
	}
	m.StationRepair = stationRepair{Catalog: catalog, Station: stations[index]}
	return m
}

func (m model) updateStationRepair(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	repair := m.StationRepair
	switch key.String() {
	case "esc":
		m.StationRepair = stationRepair{}
	case "enter":
		if repair.Testing {
			return m, nil
		}
		if repair.URL != "" {
			if err := repair.Catalog.ReplaceStationStream(repair.Station.ID, repair.URL); err != nil {
				m.StationRepair.Status = err.Error()
				return m, nil
			}
			radio.Stations = repair.Catalog.Stations()
			m.PlaybackStatus = "Saved replacement for " + repair.Station.Name + ". Press Enter to retry."
			m.StationRepair = stationRepair{}
			return m, nil
		}
		parsed, err := radio.ParseStreamURL(strings.TrimSpace(repair.Input))
		if err != nil {
			m.StationRepair.Status = err.Error()
			return m, nil
		}
		address := parsed.String()
		m.StationRepair.Testing = true
		m.StationRepair.Status = "Checking response headers…"
		m.StationRepairRequest++
		request := m.StationRepairRequest
		return m, func() tea.Msg {
			probe, err := probeStationStream(&http.Client{Timeout: stationProbeTimeout}, address)
			return repairProbeMsg{Request: request, URL: address, Probe: probe, Err: err}
		}
	default:
		if !repair.Testing && repair.URL == "" {
			m.StationRepair.Input = editLine(repair.Input, key)
		}
	}
	return m, nil
}

func (m model) updateRepairProbe(msg repairProbeMsg) model {
	if m.StationRepair.Catalog == nil || !m.StationRepair.Testing || msg.Request != m.StationRepairRequest {
		return m
	}
	m.StationRepair.Testing = false
	if msg.Err != nil {
		m.StationRepair.Status = "Endpoint check failed: " + msg.Err.Error()
		return m
	}
	m.StationRepair.URL = msg.URL
	m.StationRepair.Probe = msg.Probe
	m.StationRepair.Status = fmt.Sprintf("HTTP %d  %s", msg.Probe.Status, msg.Probe.Header.Get("Content-Type"))
	return m
}

func (m model) renderStationRepair() string {
	repair := m.StationRepair
	rows := []string{repair.Station.Name, "Current  " + repair.Station.StreamURL, "Replacement  " + repair.Input}
	if repair.Probe.Redirects > 0 {
		rows = append(rows, "Redirects to  "+repair.Probe.FinalURL)
	}
	if repair.Status != "" {
		rows = append(rows, repair.Status)
	}
	footer := "enter check endpoint • ctrl+u clear • esc cancel"
	if repair.URL != "" {
		footer = "enter save replacement • esc discard"
	} else if repair.Testing {
		footer = "esc cancel"
	}
	return ui.RenderInfoList("REPAIR STATION", rows, m.Width, footer)
}
