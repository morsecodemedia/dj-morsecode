package main

import (
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"os/exec"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationRepair struct {
	Catalog     *radio.Catalog
	Station     radio.Station
	Input       string
	URL         string
	Probe       stationProbe
	Status      string
	Testing     bool
	Promote     bool
	BackupIndex int
}

type repairProbeMsg struct {
	Request uint64
	URL     string
	Probe   stationProbe
	Err     error
}

func (m model) openStationRepair() model {
	id := m.selectedHealthStation()
	if id == "" {
		return m
	}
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
	case "up", "k", "down", "j":
		if repair.Promote && !repair.Testing && repair.URL == "" {
			delta := 1
			if key.String() == "up" || key.String() == "k" {
				delta = -1
			}
			m.StationRepair.BackupIndex = max(0, min(repair.BackupIndex+delta, len(repair.Station.BackupURLs)-1))
		} else if !repair.Promote && !repair.Testing && repair.URL == "" {
			m.StationRepair.Input = editLine(repair.Input, key)
		}
	case "enter":
		if repair.Testing {
			return m, nil
		}
		if repair.URL != "" {
			catalog, err := radio.OpenUserCatalog()
			if err == nil {
				if repair.Promote {
					err = catalog.PromoteStationBackup(repair.Station.ID, repair.URL)
				} else {
					err = catalog.ReplaceStationStream(repair.Station.ID, repair.URL)
				}
			}
			if err != nil {
				m.StationRepair.Status = err.Error()
				return m, nil
			}
			radio.Stations = catalog.Stations()
			m.PlaybackStatus = "Saved replacement for " + repair.Station.Name + ". Press Enter to retry."
			m.StationRepair = stationRepair{}
			return m, nil
		}
		input := repair.Input
		if repair.Promote {
			input = repair.Station.BackupURLs[repair.BackupIndex]
		}
		parsed, err := radio.ParseStreamURL(strings.TrimSpace(input))
		if err != nil {
			m.StationRepair.Status = err.Error()
			return m, nil
		}
		address := parsed.String()
		m.StationRepair.Testing = true
		m.StationRepair.Status = "Checking response headers…"
		m.StationRepairRequest++
		request := m.StationRepairRequest
		if repair.Promote {
			m.StationRepair.Status = "Checking audio with mpv…"
			return m, func() tea.Msg {
				mpv, err := exec.LookPath("mpv")
				if err == nil && !verifyStationAudio(mpv, address) {
					err = fmt.Errorf("mpv could not verify audio")
				}
				return repairProbeMsg{Request: request, URL: address, Err: err}
			}
		}
		return m, func() tea.Msg {
			client := remote.Client(stationProbeTimeout, address)
			defer client.CloseIdleConnections()
			probe, err := probeStationStream(client, address)
			return repairProbeMsg{Request: request, URL: address, Probe: probe, Err: err}
		}
	default:
		if !repair.Promote && !repair.Testing && repair.URL == "" {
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
	if m.StationRepair.Promote {
		m.StationRepair.Status = "Audio verified."
	} else {
		m.StationRepair.Status = fmt.Sprintf("HTTP %d  %s", msg.Probe.Status, msg.Probe.Header.Get("Content-Type"))
	}
	return m
}

func (m model) renderStationRepair() string {
	repair := m.StationRepair
	if repair.Promote {
		rows := []string{repair.Station.Name}
		footer := "↑/↓ select • enter test • esc back"
		if repair.URL != "" {
			rows = append(rows, "Primary "+repair.URL, "Backup 1 "+repair.Station.StreamURL)
			for _, address := range repair.Station.BackupURLs {
				if address != repair.URL && address != repair.Station.StreamURL {
					rows = append(rows, "Backup "+address)
				}
			}
			footer = "enter save • esc discard"
		} else {
			for i, address := range repair.Station.BackupURLs {
				if i == repair.BackupIndex {
					address = "▶ " + address
				}
				rows = append(rows, address)
			}
		}
		return ui.RenderInfoList("PROMOTE BACKUP", append(rows, repair.Status), m.Width, footer)
	}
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

func (m model) openBackupPromotion() (tea.Model, tea.Cmd) {
	m = m.openStationRepair()
	if m.StationRepair.Catalog == nil {
		return m, nil
	}
	if len(m.StationRepair.Station.BackupURLs) == 0 {
		m.StationRepair = stationRepair{}
		m.PlaybackStatus = "This station has no backup endpoints."
		return m, nil
	}
	m.StationRepair.Promote = true
	return m, nil
}
