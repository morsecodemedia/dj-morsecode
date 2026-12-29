package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"io"
	"strings"
	"testing"
	"time"
)

func TestRadioCalibrationRequiresRecentSampleAndApproval(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	capturePath, err := appConfigPath(radioCalibrationFile)
	if err != nil {
		t.Fatal(err)
	}
	config, err := appConfigPath(radioEndpointOffsetsFile)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := radioEndpointKey("station", "https://fixture.example/radio")
	capture := radioCalibration{Station: "station", Endpoint: endpoint, Sample: now, Until: now.Add(time.Minute),
		Position: 41 * time.Second, Correction: time.Second, Usable: true}
	if err := saveStateJSON(capturePath, capture); err != nil {
		t.Fatal(err)
	}
	args := []string{"mark", "42300"}
	if err := runRadioCalibration(args, strings.NewReader("no\n"), io.Discard, now); err != nil {
		t.Fatal(err)
	}
	if offsets, err := readOptionalJSON[map[string]int64](config); err != nil || len(offsets) != 0 {
		t.Fatalf("declined offsets=%v, %v", offsets, err)
	}
	if err := runRadioCalibration(args, strings.NewReader("yes\n"), io.Discard, now.Add(15*time.Second)); err == nil {
		t.Fatal("accepted a stale calibration sample")
	}
	if err := runRadioCalibration(args, strings.NewReader("yes\n"), io.Discard, now); err != nil {
		t.Fatal(err)
	}
	if offsets, err := readOptionalJSON[map[string]int64](config); err != nil || offsets[endpoint] != 2300 {
		t.Fatalf("saved offsets=%v, %v", offsets, err)
	}
}

func TestEndpointCalibrationPreviewResetAndFailover(t *testing.T) {
	setStationImportConfig(t)
	station := radio.Station{ID: "test", StreamURL: "https://primary.example/stream", BackupURLs: []string{"https://backup.example/listen?private=hidden"}}
	path, _ := appConfigPath(radioLyricOffsetsFile)
	if err := saveStateJSON(path, map[string]int64{station.ID: 1200}); err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) string {
		t.Helper()
		var out strings.Builder
		if err := reviewEndpointCalibration(station, args, strings.NewReader("yes\n"), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	call("preview", station.ID, "2", "-1500")
	if got := call("list", station.ID); strings.Contains(got, "hidden") || strings.Contains(got, "-1500") {
		t.Fatal(got)
	}
	call("set", station.ID, "2", "-1500")
	if got := call("compare", station.ID, "1", "2"); !strings.Contains(got, "-2700 ms") || strings.Contains(got, "hidden") {
		t.Fatal(got)
	}
	primary := radioLyricClock{endpoint: radioEndpointKey(station.ID, station.StreamURL)}
	backup := radioLyricClock{endpoint: radioEndpointKey(station.ID, station.BackupURLs[0])}
	now := time.Now()
	primary.refreshCalibration(station.ID, now)
	backup.refreshCalibration(station.ID, now)
	if primary.correction != 1200*time.Millisecond || backup.correction != -1500*time.Millisecond || backup.calibrationSource != "endpoint override" {
		t.Fatalf("primary=%+v backup=%+v", primary, backup)
	}
	call("reset", station.ID, "2")
	backup.refreshCalibration(station.ID, now.Add(4*time.Second))
	if backup.correction != 1200*time.Millisecond || backup.calibrationSource != "station fallback" {
		t.Fatal(backup)
	}
}
