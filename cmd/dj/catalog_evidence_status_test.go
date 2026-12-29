package main

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestBatchEvidenceReverifiesExistingTermsAndReviewsGenre(t *testing.T) {
	station := radio.Station{ID: "fixture", Name: "Fixture", Genre: "Classical", Tags: []string{"Ambient"},
		ClassificationEvidence: map[string][]radio.FieldEvidence{
			"tags":  {{Value: "Ambient", Source: "Publisher", VerifiedOn: "2000-01-01"}},
			"genre": {{Value: "Classical", Source: "Older listing"}},
		}}
	draft := applyBatchEvidence(station, []stationEvidence{{"Publisher", "Ambient and Jazz programming"}},
		[]string{"Ambient"}, nil, nil, []string{"Jazz"}, bufio.NewScanner(strings.NewReader("y\ny\n")), &bytes.Buffer{})
	if draft.Genre != "Jazz" || len(draft.Tags) != 1 || len(draft.ClassificationEvidence["tags"]) != 1 ||
		draft.ClassificationEvidence["tags"][0].VerifiedOn != time.Now().UTC().Format(time.DateOnly) ||
		station.ClassificationEvidence["tags"][0].VerifiedOn != "2000-01-01" ||
		len(draft.ClassificationEvidence["genre"]) != 1 || draft.ClassificationEvidence["genre"][0].Value != "Jazz" {
		t.Fatalf("before %+v; drafted %+v", station, draft)
	}
}

func TestLyricCalibrationExplicitZeroIsDifferentFromReset(t *testing.T) {
	setStationImportConfig(t)
	path, _ := appConfigPath(radioLyricOffsetsFile)
	if err := saveStateJSON(path, map[string]int64{"old-station": 0}); err != nil {
		t.Fatal(err)
	}
	if offset, enabled := radioLyricCorrection("old-station"); offset != 0 || !enabled {
		t.Fatal(offset, enabled)
	}
	if err := manageRadioLyricOffsets([]string{"old-station", "reset"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, enabled := radioLyricCorrection("old-station"); enabled {
		t.Fatal("calibration remained enabled")
	}
}

func TestCatalogEvidencePriorityRanksConflictsAndAge(t *testing.T) {
	cutoff := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	stations := []radio.Station{
		{ID: "undated", Tags: []string{"Jazz"}, ClassificationEvidence: map[string][]radio.FieldEvidence{"tags": {{Value: "Jazz"}}}},
		{ID: "current", Tags: []string{"Jazz"}, ClassificationEvidence: map[string][]radio.FieldEvidence{"tags": {{Value: "jazz", VerifiedOn: "2026-10-01"}}}},
		{ID: "conflict", Genre: "Jazz", ClassificationEvidence: map[string][]radio.FieldEvidence{"genre": {{Value: "Rock", VerifiedOn: "2026-11-01"}}}},
		{ID: "stale", Tags: []string{"Jazz"}, ClassificationEvidence: map[string][]radio.FieldEvidence{"tags": {{Value: "Jazz", VerifiedOn: "2026-04-01"}}}},
	}
	var out bytes.Buffer
	if err := writeCatalogEvidencePriority(stations, cutoff, &out); err != nil {
		t.Fatal(err)
	}
	got := strings.Split(out.String(), "\n")
	if len(got) != 5 || !strings.HasPrefix(got[0], "conflict") || !strings.HasPrefix(got[1], "stale") || !strings.HasPrefix(got[2], "undated") {
		t.Fatal(out.String())
	}
}
