package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) playbackInspectorRows() []string {
	snapshot := m.LastPlayback
	requested := m.PendingStationID
	if requested == "" {
		requested = m.PendingMedia.Ref.Name
	}
	confirmed := m.CurrentStationID
	if confirmed == "" {
		confirmed = m.SourceMedia.Ref.Name
	}
	rows := []string{
		fmt.Sprintf("Requested  %s (entry %d)", requested, m.PendingEntryID),
		fmt.Sprintf("Confirmed  %s (entry %d)", confirmed, m.PlayingEntryID),
		fmt.Sprintf("mpv entry  %d (root %d)", snapshot.EntryID, snapshot.RootID),
		"Path  " + snapshot.Path,
		fmt.Sprintf("Sample valid %t  idle %t  paused %t  muted %t  volume %.0f%%", snapshot.Valid, snapshot.IsIdle, snapshot.Paused, snapshot.Muted, snapshot.Volume),
		fmt.Sprintf("Position %s  duration %s", snapshot.Position.Round(time.Second), snapshot.Duration.Round(time.Second)),
		fmt.Sprintf("Normalized  %s  %s — %s", m.PlaybackItem.Type, m.PlaybackItem.Artist, m.PlaybackItem.Title),
		"Track ID  " + m.LastTrack,
		fmt.Sprintf("Lyrics  %s  lookup %s", m.LyricsState, m.LyricsLookupDuration),
	}
	rows = append(rows, m.playbackIncidentRows()...)
	rows = append(rows, m.EndpointEvents...)
	if snapshot.Error != "" {
		rows = append(rows, "mpv  "+snapshot.Error)
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, "Playback  "+m.PlaybackStatus)
	}
	if m.SourceMedia.Valid() {
		rows = append(rows, fmt.Sprintf("Source  %s  %s", m.SourceMedia.Ref.Source.Kind, m.SourceMedia.Ref.URI))
	}
	if m.EnrichmentMatch.Provider != "" {
		rows = append(rows, fmt.Sprintf("Enrichment  %s  %.0f%%  %s — %s",
			m.EnrichmentMatch.Provider, m.EnrichmentMatch.Confidence*100,
			m.EnrichmentMatch.Track.Artist, m.EnrichmentMatch.Track.Title))
	}
	if m.ObservationHistory != nil {
		outcomes := m.ObservationHistory.StationOutcomes()
		if len(outcomes) > 0 {
			event := outcomes[len(outcomes)-1]
			rows = append(rows, fmt.Sprintf("Last tune  %s  %s  %s", event.StationID, event.Kind, event.ObservedAt.Local().Format("15:04:05")))
		}
		if err := m.ObservationHistory.Err(); err != nil {
			rows = append(rows, "History storage  "+err.Error())
		}
	}
	for _, key := range slices.Sorted(maps.Keys(snapshot.Metadata)) {
		name := strings.ToLower(key)
		if strings.Contains(name, "token") || strings.Contains(name, "password") || strings.Contains(name, "key") || strings.Contains(name, "authorization") || strings.Contains(name, "cookie") {
			rows = append(rows, "Raw "+key+"  [redacted]")
		} else {
			rows = append(rows, "Raw "+key+"  "+snapshot.Metadata[key])
		}
	}
	for i, row := range rows {
		rows[i] = safeDiagnostic(row)
	}
	return rows
}

func (m model) renderPlaybackInspector() string {
	lines := m.playbackInspectorRows()
	rows := m.infoListRows()
	start := min(m.PlaybackInspectorOffset, max(0, len(lines)-rows))
	end := min(len(lines), start+rows)
	return ui.RenderInfoList("PLAYBACK INSPECTOR", lines[start:end], m.Width, "↑/↓ scroll • x export report • p or esc to return")
}
