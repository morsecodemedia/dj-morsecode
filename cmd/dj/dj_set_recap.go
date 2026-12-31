package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type setVisit struct {
	StationID, Name       string
	Phase, Target, Energy int
	Fallback              bool
}

type setRecap struct {
	Name         string
	FinishedAt   time.Time
	Complete     bool
	FinishReason string `json:",omitempty"`
	Visits       []setVisit
	Plan         [3]setStagePlan   `json:",omitzero"`
	Results      [3]setStageResult `json:",omitzero"`
}

type setRecapView struct {
	Open         bool
	Index, Visit int
	Recaps       []setRecap
	Status       string
}

func (m model) recapsPath() string {
	if m.DJSetProgressPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(m.DJSetProgressPath), "dj-set-recaps.json")
}

func (m model) readSetRecaps() ([]setRecap, error) {
	path := m.recapsPath()
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var recaps []setRecap
	err = json.Unmarshal(data, &recaps)
	return recaps, err
}

func (m model) finishSetRecap(complete bool, reason string) model {
	if !m.DJSet.active() || m.recapsPath() == "" {
		return m
	}
	recaps, err := m.readSetRecaps()
	if err == nil {
		name := m.DJSet.Name
		if strings.TrimSpace(name) == "" {
			name = m.DJSet.Intent.Name
		}
		recaps = append([]setRecap{{Name: name, FinishedAt: time.Now(), Complete: complete, FinishReason: reason, Visits: m.DJSet.Visits, Plan: m.DJSet.recapPlan(), Results: m.DJSet.StageResults}}, recaps...)
		err = saveStateJSON(m.recapsPath(), recaps[:min(len(recaps), 30)])
	}
	if err != nil {
		m.PlaybackStatus = "Save set recap: " + safeDiagnostic(err.Error())
	}
	return m
}

func (m model) recordSetVisit() model {
	if !m.DJSet.active() || m.ActiveIntent.ID != m.DJSet.Intent.ID {
		return m
	}
	station, ok := m.CurrentStation()
	if !ok {
		return m
	}
	phase := m.DJSet.Phase
	target := m.DJSet.target(phase)
	endpoints := station.Endpoints(m.StreamPreference)
	visit := setVisit{StationID: station.ID, Name: station.Name, Phase: phase, Target: target, Energy: station.Energy,
		Fallback: m.RecoveringStation || station.Energy != target || len(m.FailedStationIDs) > 0 ||
			len(endpoints) > 0 && m.StationEndpoint != endpoints[0]}
	result := &m.DJSet.StageResults[phase]
	result.EndpointRecovery = result.EndpointRecovery || m.RecoveringStation || len(endpoints) > 0 && m.StationEndpoint != endpoints[0]
	if m.DJSet.Custom[phase].ShowStation != "" {
		result.FollowedShow = result.FollowedShow || m.DJSet.Custom[phase].BroadcastSeconds > 0
		result.ShowUnavailable = result.ShowUnavailable || m.DJSet.Custom[phase].BroadcastSeconds == 0
	}
	if visits := m.DJSet.Visits; len(visits) == 0 || visits[len(visits)-1] != visit {
		m.DJSet.Visits = append(slices.Clone(visits[max(0, len(visits)-39):]), visit)
	}
	return m
}

func (m model) openSetRecaps() model {
	m.DJSet.Open = false
	recaps, err := m.readSetRecaps()
	m.DJSetRecaps = setRecapView{Open: true, Recaps: recaps}
	if err != nil {
		m.DJSetRecaps.Status = safeDiagnostic(err.Error())
	}
	return m
}

func (m model) updateSetRecaps(key string) model {
	v := &m.DJSetRecaps
	if key == "esc" {
		v.Open = false
		m.DJSet.Open = true
		return m
	}
	if len(v.Recaps) == 0 {
		return m
	}
	switch key {
	case "left", "h":
		v.Index = max(0, v.Index-1)
		v.Visit = 0
	case "right", "l":
		v.Index = min(v.Index+1, len(v.Recaps)-1)
		v.Visit = 0
	case "up", "k":
		v.Visit = max(0, v.Visit-1)
	case "down", "j":
		v.Visit = min(v.Visit+1, max(0, len(v.Recaps[v.Index].Visits)-1))
	case "c":
		m = openCollectionFromRecap(m, v.Recaps[v.Index])
	case "v":
		recap := v.Recaps[v.Index]
		var matching int
		for _, other := range v.Recaps {
			if other.Name == recap.Name && !other.FinishedAt.Equal(recap.FinishedAt) {
				matching++
				if matching == 1 {
					v.Status = fmt.Sprintf("This run %d visits · %s run %d visits", len(recap.Visits), other.FinishedAt.Local().Format("Jan 2"), len(other.Visits))
				}
			}
		}
		if matching == 0 {
			v.Status = "No other runs for this set."
		}
	case "enter":
		visits := v.Recaps[v.Index].Visits
		if v.Visit >= len(visits) {
			return m
		}
		if station, ok := radio.Find(visits[v.Visit].StationID); ok {
			next, started := m.loadStation(*station)
			if started {
				next = next.cancelActiveDJSet()
				next.ActiveIntent = radio.Intent{}
				next.DJSetRecaps.Open = false
			}
			return next
		}
		v.Status = "That station is no longer in the catalog."
	}
	return m
}

func (m model) renderSetRecaps() string {
	v := m.DJSetRecaps
	const footer = "←/→ choose set • ↑/↓ station • ↵ retune • v compare • c collection • esc"
	rows := []string{"No DJ Set recaps yet."}
	if len(v.Recaps) > 0 {
		recap := v.Recaps[v.Index]
		flag := "ended early"
		if recap.Complete {
			flag = "completed"
		}
		rows = []string{fmt.Sprintf("%d/%d  %s · %s · %s", v.Index+1, len(v.Recaps), recap.Name, recap.FinishedAt.Local().Format("Jan 2 15:04"), flag)}
		count := m.visibleListRows(footer, 2)
		start := min(max(0, v.Visit-count/2), max(0, len(recap.Visits)-count))
		for i, visit := range recap.Visits[start:min(start+count, len(recap.Visits))] {
			stage := setStages[min(max(0, visit.Phase), len(setStages)-1)]
			line := fmt.Sprintf("%s · %s · energy %d/%d target", stage, visit.Name, visit.Energy, visit.Target)
			if visit.Fallback {
				line += " · fallback"
			}
			if start+i == v.Visit {
				line = "▶ " + line
			}
			rows = append(rows, line)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("DJ SET RECAPS", rows, m.Width, footer)
}

func openCollectionFromRecap(m model, recap setRecap) model {
	var ids []string
	for _, visit := range recap.Visits {
		if station, ok := radio.Find(visit.StationID); ok && !slices.Contains(ids, station.ID) {
			ids = append(ids, station.ID)
		}
	}
	if len(ids) == 0 {
		m.DJSetRecaps.Status = "No recap stations are available."
		return m
	}
	m = m.openStationCollections()
	m.DJSetRecaps.Open = false
	v := &m.StationCollections
	v.Editing = true
	v.Draft = stationCollection{Name: cleanStationName(recap.Name + " · " + recap.FinishedAt.Local().Format("Jan 2 15-04")), IDs: ids}
	v.Status = "Review stations from the recap before saving."
	return m
}
