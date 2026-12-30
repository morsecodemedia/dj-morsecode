package main

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

type radioLyricTrace struct {
	file  *os.File
	start time.Time
	count int
}

type radioLyricTraceRow struct {
	ElapsedMS    int64  `json:"elapsed_ms"`
	Event        string `json:"event"`
	Anchor       string `json:"anchor"`
	CorrectionMS int64  `json:"correction_ms"`
	CueDelayMS   *int64 `json:"cue_delay_ms,omitempty"`
}

func openRadioLyricTrace(path string) (*radioLyricTrace, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return &radioLyricTrace{file: file, start: time.Now()}, nil
}

func (trace *radioLyricTrace) close() error {
	if trace == nil || trace.file == nil {
		return nil
	}
	err := trace.file.Close()
	trace.file = nil
	return err
}

func (trace *radioLyricTrace) transition(before, after model, now time.Time) {
	if trace == nil || trace.file == nil {
		return
	}
	if now.Sub(trace.start) > 2*time.Minute || trace.count >= 256 {
		_ = trace.close()
		return
	}
	a, b := before.RadioLyricsClock, after.RadioLyricsClock
	event := ""
	switch {
	case before.CurrentStationID != "" && after.CurrentStationID == "":
		event = "station ended or recovering"
	case after.CurrentStationID == "":
		return
	case before.PlayingEntryID != after.PlayingEntryID:
		event = "station playback started"
	case before.RadioTrackGeneration != after.RadioTrackGeneration:
		event = "track boundary"
	case a.anchored != b.anchored || a.publisherAnchor != b.publisherAnchor:
		event = "anchor changed"
	case a.correction != b.correction:
		event = "correction changed"
	case before.CurrentCue != after.CurrentCue:
		event = "cue advanced"
	case before.LyricsState != after.LyricsState:
		event = "lookup state changed"
	default:
		return
	}
	anchor := "unavailable"
	switch {
	case b.anchored && b.publisherAnchor:
		anchor = "publisher"
	case b.anchored:
		anchor = "observed boundary"
	case b.lostAnchor:
		anchor = "lost after discontinuity"
	}
	row := radioLyricTraceRow{ElapsedMS: now.Sub(trace.start).Milliseconds(), Event: event, Anchor: anchor, CorrectionMS: b.correction.Milliseconds()}
	if timeline := after.playbackLyricsSong().Timeline; after.CurrentStationID != "" && after.CurrentCue >= 0 && after.CurrentCue < len(timeline) {
		delay := (after.lyricPlaybackPosition() - timeline[after.CurrentCue].Time).Milliseconds()
		row.CueDelayMS = &delay
	}
	trace.count++
	if err := json.NewEncoder(trace.file).Encode(row); err != nil && !errors.Is(err, os.ErrClosed) {
		_ = trace.close()
	}
}
