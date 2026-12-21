package main

import (
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func TestDJNoteUsesLastConfirmedTuneAndCooldown(t *testing.T) {
	config := t.TempDir()
	t.Setenv("HOME", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("AppData", config)
	sink := observation.OpenUserListeningSink()
	now := time.Now()
	events := []observation.StationObservation{
		{Kind: observation.StationTuneConfirmed, StationID: "old", ObservedAt: now.Add(-9 * 24 * time.Hour)},
		{Kind: observation.StationTuneFailed, StationID: "old", ObservedAt: now.Add(-time.Hour)},
		{Kind: observation.StationTuneConfirmed, StationID: "recent", ObservedAt: now.Add(-2 * 24 * time.Hour)},
		{Kind: observation.StationTuneConfirmed, StationID: "another", ObservedAt: now.Add(-8 * 24 * time.Hour)},
	}
	for _, event := range events {
		if err := sink.RecordStation(event); err != nil {
			t.Fatal(err)
		}
	}
	m := model{ObservationHistory: sink}
	m.noteStationReturn("recent", now)
	if m.DJNote != "" {
		t.Fatal("recently heard station should not trigger a note")
	}
	m.noteStationReturn("old", now)
	if m.DJNote != "Last heard this station 9 days ago." {
		t.Fatalf("incorrect note %q", m.DJNote)
	}
	m.DJNote = ""
	m.noteStationReturn("another", now.Add(time.Minute))
	if m.DJNote != "" {
		t.Fatal("note ignored cooldown")
	}
}
