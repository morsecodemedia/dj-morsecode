package main

import (
	"strings"
	"testing"
)

func TestSummarizeLyricTrace(t *testing.T) {
	rows := `{"elapsed_ms":10,"event":"track boundary","anchor":"unavailable"}
{"elapsed_ms":40,"event":"anchor changed","anchor":"publisher"}
{"elapsed_ms":85,"event":"cue advanced","anchor":"publisher","cue_delay_ms":-9}
{"elapsed_ms":90,"event":"station ended or recovering","anchor":"lost after discontinuity"}
{"elapsed_ms":95,"event":"station playback started","anchor":"unavailable"}
{"elapsed_ms":110,"event":"track boundary","anchor":"observed boundary"}
{"elapsed_ms":200,"event":"cue advanced","anchor":"observed boundary","cue_delay_ms":15}`
	report, err := summarizeLyricTrace(strings.NewReader(rows))
	if err != nil {
		t.Fatal(err)
	}
	if report.trackToAnchor != (traceDelay{count: 2, min: 0, max: 30, total: 30}) ||
		report.anchorToCue != (traceDelay{count: 2, min: 45, max: 90, total: 135}) ||
		report.cueDelay != (traceDelay{count: 2, min: -9, max: 15, total: 6}) {
		t.Fatalf("unexpected timing report: %+v", report)
	}
}

func TestSummarizeLyricTraceRejectsInvalidRows(t *testing.T) {
	const valid = "{\"event\":\"track boundary\",\"anchor\":\"unavailable\"}\n"
	for _, rows := range []string{
		strings.Repeat(valid, 257),
		"{\"event\":\"private-title\",\"anchor\":\"unavailable\"}",
		strings.Replace(valid, "{", "{\"elapsed_ms\":1,", 1) + valid,
		strings.Repeat(" ", 4097),
	} {
		if _, err := summarizeLyricTrace(strings.NewReader(rows)); err == nil || strings.Contains(err.Error(), "private-title") {
			t.Fatalf("expected a redacted validation error, got %v", err)
		}
	}
}
