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
