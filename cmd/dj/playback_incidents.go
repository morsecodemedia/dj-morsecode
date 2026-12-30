package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"time"
)

type incidentPhase string

const (
	incidentStationRequest incidentPhase = "station request"
	incidentMediaRequest   incidentPhase = "media request"
	incidentConfirm        incidentPhase = "confirmed"
	incidentTimeout        incidentPhase = "startup timeout"
	incidentFallback       incidentPhase = "backup endpoint"
	incidentRecovery       incidentPhase = "recovery started"
	incidentRecovered      incidentPhase = "recovered"
	incidentFailed         incidentPhase = "playback failed"
)

const playbackIncidentFile = "playback-incidents.json"
const playbackIncidentLimit = 24

type playbackIncident struct {
	At      time.Time     `json:"at"`
	Phase   incidentPhase `json:"phase"`
	Elapsed time.Duration `json:"elapsed_ns,omitempty"`
}

func (m model) notePlaybackIncident(now time.Time, phase incidentPhase, since time.Time) model {
	elapsed := time.Duration(0)
	if !since.IsZero() && now.After(since) {
		elapsed = now.Sub(since).Round(time.Millisecond)
	}
	start := max(0, len(m.PlaybackIncidents)-playbackIncidentLimit+1)
	m.PlaybackIncidents = append(slices.Clone(m.PlaybackIncidents[start:]), playbackIncident{At: now, Phase: phase, Elapsed: elapsed})
	if os.Getenv("DJ_MORSECODE_PLAYBACK_INCIDENTS") == "1" {
		if path, err := appConfigPath(playbackIncidentFile); err == nil {
			_ = saveStateJSON(path, m.PlaybackIncidents)
		}
	}
	return m
}

func exportPlaybackIncidents(out io.Writer) error {
	path, err := appConfigPath(playbackIncidentFile)
	if err != nil {
		return err
	}
	events, err := readOptionalJSON[[]playbackIncident](path)
	if err != nil {
		return err
	}
	result := make([]playbackIncident, 0, playbackIncidentLimit)
	for _, event := range events[max(0, len(events)-playbackIncidentLimit):] {
		if knownIncidentPhase(event.Phase) {
			result = append(result, event)
		}
	}
	return json.NewEncoder(out).Encode(result)
}

func knownIncidentPhase(phase incidentPhase) bool {
	known := []incidentPhase{incidentStationRequest, incidentMediaRequest, incidentConfirm, incidentTimeout,
		incidentFallback, incidentRecovery, incidentRecovered, incidentFailed}
	return slices.Contains(known, phase)
}

func (m model) playbackIncidentRows() []string {
	if len(m.PlaybackIncidents) == 0 {
		return nil
	}
	rows := []string{"Playback incident timeline"}
	origin := m.PlaybackIncidents[0].At
	for _, event := range m.PlaybackIncidents {
		if !knownIncidentPhase(event.Phase) {
			continue
		}
		row := fmt.Sprintf("+%s  %s", max(0, event.At.Sub(origin)).Round(time.Millisecond), event.Phase)
		if event.Elapsed > 0 {
			row += fmt.Sprintf(" (%s elapsed)", event.Elapsed)
		}
		rows = append(rows, row)
	}
	return rows
}
