package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestListeningDrilldownReportsCachedPublisherAiring(t *testing.T) {
	setStationImportConfig(t)
	const stationID = "fixture-history"
	const scheduleURL = "https://example.org/fixture-schedule.json"
	root, err := appConfigPath(".")
	if err != nil {
		t.Fatal(err)
	}
	station := radio.Station{ID: stationID, Name: "Fixture station", StreamURL: "https://example.org/live", ScheduleURL: scheduleURL}
	if err := saveStateJSON(filepath.Join(root, "stations.json"), []radio.Station{station}); err != nil {
		t.Fatal(err)
	}
	begin := time.Now().Truncate(time.Hour).Add(-time.Hour)
	end := begin.Add(45 * time.Minute)
	now := end.Add(time.Minute)
	path, err := scheduleCachePath(scheduleURL, true)
	if err != nil {
		t.Fatal(err)
	}
	schedule := stationSchedule{Programs: []radioProgram{{
		Title: "Verified fixture show", Start: begin, End: end, PublisherDated: true,
	}}}
	if err := saveStateJSON(path, cachedRadioSchedule{Checked: now, Data: schedule}); err != nil {
		t.Fatal(err)
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.RecordRadioListen(observation.RadioTrackListen{
		StationID: stationID, Artist: "Fixture artist", Title: "Fixture song", PlayedAt: begin.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	args := []string{begin.Format(time.DateOnly), now.Format(time.DateOnly), "station:" + stationID}
	if err := listeningDrilldown(args, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "1 radio observations · \"fixture-history\" · \"Verified fixture show\"") {
		t.Fatalf("expected schedule context in %q", output.String())
	}
	if err := retainPublisherAirings(path+".airings", time.Now(), cachedRadioSchedule{Checked: now, Data: schedule}); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, cachedRadioSchedule{Checked: time.Now()}); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if err := listeningDrilldown(args, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "1 radio observations · \"fixture-history\" · \"Verified fixture show\"") {
		t.Fatalf("expected archived schedule context in %q", output.String())
	}
}

func TestHistoricalAiringsRequireConsistentPublisherEvidence(t *testing.T) {
	start := time.Date(2026, 7, 7, 15, 0, 0, 0, time.UTC)
	program := radioProgram{Title: "Publisher show", Start: start, End: start.Add(time.Hour), AiringID: "one", PublisherDated: true}
	schedule := func(p radioProgram, checked time.Time) cachedRadioSchedule {
		return cachedRadioSchedule{Checked: checked, Data: stationSchedule{Programs: []radioProgram{p}}}
	}
	confirmed := schedule(program, program.End)
	cancelled := program
	cancelled.Cancelled = true
	moved := program
	moved.OriginalStart, moved.Start, moved.End = program.Start, program.End, program.End.Add(time.Hour)
	overlap := program
	overlap.Title = "Different show"
	recurring := program
	recurring.PublisherDated = false
	otherID := program
	otherID.AiringID = "two"
	cases := []struct {
		name string
		rows []cachedRadioSchedule
		at   time.Time
		want bool
	}{
		{"confirmed", []cachedRadioSchedule{confirmed}, start, true},
		{"before completion", []cachedRadioSchedule{schedule(program, start)}, start, false},
		{"superseded only", []cachedRadioSchedule{schedule(program, time.Time{})}, start, false},
		{"recurring grid", []cachedRadioSchedule{schedule(recurring, program.End)}, start, false},
		{"cancelled", []cachedRadioSchedule{confirmed, schedule(cancelled, program.End)}, start, false},
		{"moved", []cachedRadioSchedule{confirmed, schedule(moved, moved.End)}, start, false},
		{"overlap", []cachedRadioSchedule{confirmed, schedule(overlap, program.End)}, start, false},
		{"conflicting IDs", []cachedRadioSchedule{confirmed, schedule(otherID, program.End)}, start, false},
		{"end is exclusive", []cachedRadioSchedule{confirmed}, program.End, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := (historicalAirings{"test": tc.rows}).match("test", tc.at)
			if ok != tc.want || ok && (got.title != program.Title || !got.start.Equal(start)) {
				t.Fatalf("match = %#v, %t", got, ok)
			}
		})
	}
}

func TestHistoricalAiringArchiveRetainsReviewedEvidenceAfterRollover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schedule.airings")
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	program := radioProgram{Title: "Past show", AiringID: "fixture-1", PublisherDated: true,
		Start: now.AddDate(0, 0, -14), End: now.AddDate(0, 0, -14).Add(time.Hour), Description: "unneeded publisher text"}
	old := program
	old.Start, old.End = old.Start.AddDate(0, 0, -airingArchiveDays), old.End.AddDate(0, 0, -airingArchiveDays)
	predicted := program
	predicted.AiringID, predicted.Start, predicted.End = "fixture-2", program.End, program.End.Add(time.Hour)
	snapshot := cachedRadioSchedule{Checked: program.End, Data: stationSchedule{Programs: []radioProgram{program, old, predicted}}}
	if err := retainPublisherAirings(path, now, snapshot, snapshot); err != nil {
		t.Fatal(err)
	}
	rows, err := readOfflineAuditFile[[]archivedPublisherAiring](path, airingArchiveMaxBytes)
	if err != nil || len(rows) != 1 || rows[0].Program.Description != "" {
		t.Fatalf("unexpected retained rows: %+v, %v", rows, err)
	}
	archived := func() historicalAirings {
		return historicalAirings{"station": readArchivedPublisherAirings(path, program.Start, now, now)}
	}
	if found, ok := archived().match("station", program.Start); !ok || found.title != program.Title {
		t.Fatalf("archived airing was not found: %+v", found)
	}
	program.Cancelled = true
	correction := cachedRadioSchedule{Checked: program.End.Add(time.Hour), Data: stationSchedule{Programs: []radioProgram{program}}}
	if err := retainPublisherAirings(path, now, correction); err != nil {
		t.Fatal(err)
	}
	if _, ok := archived().match("station", program.Start); ok {
		t.Fatal("publisher cancellation did not veto archived airing")
	}
}
