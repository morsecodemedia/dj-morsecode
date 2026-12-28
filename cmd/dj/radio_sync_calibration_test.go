package main

import (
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
