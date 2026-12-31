package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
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
	incidentQueueSkip      incidentPhase = "queue item skipped"
	incidentProviderStart  incidentPhase = "provider checks started"
	incidentProviderFinish incidentPhase = "provider checks finished"
	incidentTransport      incidentPhase = "transport failure"
	incidentAuthorization  incidentPhase = "authorization failure"
	incidentMissingMedia   incidentPhase = "missing media"
	incidentQueueStorage   incidentPhase = "queue storage failure"
)

const playbackIncidentFile = "playback-incidents.json"
const playbackIncidentLimit = 24

type playbackIncident struct {
	At         time.Time     `json:"at"`
	Phase      incidentPhase `json:"phase"`
	Elapsed    time.Duration `json:"elapsed_ns,omitempty"`
	Source     source.Kind   `json:"source,omitempty"`
	QueueDepth int           `json:"queue_depth,omitempty"`
}

func (m model) notePlaybackIncident(now time.Time, phase incidentPhase, since time.Time) model {
	item := m.SourceMedia
	if m.PendingMedia.Valid() {
		item = m.PendingMedia
	}
	return m.notePlaybackIncidentFor(now, phase, since, item.Ref.Source.Kind)
}

func (m model) notePlaybackIncidentFor(now time.Time, phase incidentPhase, since time.Time, kind source.Kind) model {
	elapsed := time.Duration(0)
	if !since.IsZero() && now.After(since) {
		elapsed = now.Sub(since).Round(time.Millisecond)
	}
	start := max(0, len(m.PlaybackIncidents)-playbackIncidentLimit+1)
	m.PlaybackIncidents = append(slices.Clone(m.PlaybackIncidents[start:]), playbackIncident{At: now, Phase: phase, Elapsed: elapsed, Source: shareableIncidentSource(kind), QueueDepth: len(m.MediaQueue)})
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
	return writeShareableIncidents(out, events)
}

func knownIncidentPhase(phase incidentPhase) bool {
	known := []incidentPhase{incidentStationRequest, incidentMediaRequest, incidentConfirm, incidentTimeout,
		incidentFallback, incidentRecovery, incidentRecovered, incidentFailed, incidentQueueSkip, incidentProviderStart, incidentProviderFinish, incidentTransport, incidentAuthorization, incidentMissingMedia, incidentQueueStorage}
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
		if provider := shareableIncidentSource(event.Source); provider != "" {
			row += " · " + string(provider)
		}
		if event.QueueDepth > 0 {
			row += fmt.Sprintf(" · %d queued", event.QueueDepth)
		}
		if event.Elapsed > 0 {
			row += fmt.Sprintf(" (%s elapsed)", event.Elapsed)
		}
		rows = append(rows, row)
	}
	return rows
}

func incidentForFailure(failure mediaFailure) incidentPhase {
	switch failure {
	case failureTransport:
		return incidentTransport
	case failureMissing:
		return incidentMissingMedia
	case failureAuthorization:
		return incidentAuthorization
	default:
		return incidentFailed
	}
}

func shareableIncidentSource(kind source.Kind) source.Kind {
	switch kind {
	case source.KindLocal, source.KindNavidrome, source.KindJellyfin, source.KindPodcast, source.KindYouTube:
		return kind
	default:
		return ""
	}
}

func writeShareableIncidents(out io.Writer, events []playbackIncident) error {
	type shareableEvent struct {
		OffsetMS   int64         `json:"offset_ms"`
		Phase      incidentPhase `json:"phase"`
		ElapsedMS  int64         `json:"elapsed_ms,omitempty"`
		Source     source.Kind   `json:"source,omitempty"`
		QueueDepth int           `json:"queue_depth,omitempty"`
	}
	result := make([]shareableEvent, 0, playbackIncidentLimit)
	var origin time.Time
	for _, event := range events[max(0, len(events)-playbackIncidentLimit):] {
		if !knownIncidentPhase(event.Phase) {
			continue
		}
		if origin.IsZero() {
			origin = event.At
		}
		result = append(result, shareableEvent{max(0, event.At.Sub(origin).Milliseconds()), event.Phase,
			max(0, event.Elapsed.Milliseconds()), shareableIncidentSource(event.Source), max(0, event.QueueDepth)})
	}
	return json.NewEncoder(out).Encode(result)
}
