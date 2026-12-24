package main

import (
	"fmt"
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

type playbackIncident struct {
	At      time.Time
	Phase   incidentPhase
	Elapsed time.Duration
}

func (m model) notePlaybackIncident(now time.Time, phase incidentPhase, since time.Time) model {
	const limit = 24
	elapsed := time.Duration(0)
	if !since.IsZero() && now.After(since) {
		elapsed = now.Sub(since).Round(time.Millisecond)
	}
	start := max(0, len(m.PlaybackIncidents)-limit+1)
	m.PlaybackIncidents = append(slices.Clone(m.PlaybackIncidents[start:]), playbackIncident{At: now, Phase: phase, Elapsed: elapsed})
	return m
}

func (m model) playbackIncidentRows() []string {
	if len(m.PlaybackIncidents) == 0 {
		return nil
	}
	rows := []string{"Playback incident timeline"}
	origin := m.PlaybackIncidents[0].At
	for _, event := range m.PlaybackIncidents {
		row := fmt.Sprintf("+%s  %s", max(0, event.At.Sub(origin)).Round(time.Millisecond), event.Phase)
		if event.Elapsed > 0 {
			row += fmt.Sprintf(" (%s elapsed)", event.Elapsed)
		}
		rows = append(rows, row)
	}
	return rows
}
