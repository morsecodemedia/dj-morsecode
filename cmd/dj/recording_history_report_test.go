package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func TestReportQualifiedRecordingsDistinctRecent(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	listens := []observation.RadioTrackListen{
		{RecordingID: "a0000000-0000-4000-8000-000000000001", Artist: "Artist A", Title: "Song", PlayedAt: now.Add(-time.Hour)},
		{RecordingID: "A0000000-0000-4000-8000-000000000001", Artist: "Artist A", Title: "Song", PlayedAt: now.Add(-time.Minute)},
		{RecordingID: "b0000000-0000-4000-8000-000000000001", Artist: "Artist B", Title: "Other", PlayedAt: now.Add(-2 * time.Hour)},
		{Artist: "No ID", Title: "Ignored", PlayedAt: now},
		{RecordingID: "c0000000-0000-4000-8000-000000000001", Artist: "Old Artist", Title: "Old", PlayedAt: now.Add(-48 * time.Hour)},
	}
	var output bytes.Buffer
	report, err := reportQualifiedRecordings(listens, now, 24*time.Hour, &output)
	if err != nil {
		t.Fatal(err)
	}
	if report.QualifiedListens != 3 || report.DistinctRecordings != 2 || report.DistinctArtists != 2 {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Recordings) != 2 || report.Recordings[0].Plays != 2 {
		t.Fatalf("recordings = %+v", report.Recordings)
	}
}
