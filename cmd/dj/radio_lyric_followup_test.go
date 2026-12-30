package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLyricTriageGroupsPrivateMissesAndClearsOnMatch(t *testing.T) {
	setStationImportConfig(t)
	t.Setenv("DJ_MORSECODE_LYRIC_TRIAGE", "1")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, msg := range []lrclibSongMsg{
		{RadioResponse: true, RadioMissing: true},
		{RadioResponse: true, Err: errors.New("provider supplied private details")},
		{RadioResponse: false},
	} {
		if err := recordLyricTriage("Artist", "Fixture", "Studio", msg, now); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := writeLyricTriage(&out, now); err != nil {
		t.Fatal(err)
	}
	report := out.String()
	if !strings.Contains(report, "no lyric candidate: 1") || !strings.Contains(report, "provider unavailable: 1") || strings.Contains(report, "private details") {
		t.Fatalf("unexpected report: %s", report)
	}
	if err := recordLyricTriage("Artist", "Fixture", "Studio", lrclibSongMsg{RadioResponse: true, Content: "fixture"}, now); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := writeLyricTriage(&out, now); err != nil || !strings.Contains(out.String(), "No recurring lyric misses") {
		t.Fatalf("expected the resolved miss to clear: %v, %s", err, &out)
	}
}

func TestCalibrationDriftRequiresConsistentIndependentReviewDays(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	edits := []endpointCalibrationEdit{
		{At: now.AddDate(0, 0, -3), After: endpointCorrection{2000, true}, Marks: 3, Spread: 100},
		{At: now.AddDate(0, 0, -2), After: endpointCorrection{2100, true}, Marks: 3, Spread: 250},
		{At: now.AddDate(0, 0, -1), After: endpointCorrection{2200, true}, Marks: 3, Spread: 300},
		{At: now, After: endpointCorrection{4000, true}, Marks: 3, Spread: 1400},
	}
	var out bytes.Buffer
	if err := writeCalibrationDrift(edits, endpointCorrection{0, true}, now, &out); err != nil || !strings.Contains(out.String(), "Preview +2100 ms") {
		t.Fatalf("expected the consistent review median: %v, %s", err, &out)
	}
	edits[2].After.Milliseconds = 4200
	out.Reset()
	if err := writeCalibrationDrift(edits, endpointCorrection{0, true}, now, &out); err != nil || !strings.Contains(out.String(), "vary too much") {
		t.Fatalf("expected the outlier to suppress the suggestion: %v, %s", err, &out)
	}
}
