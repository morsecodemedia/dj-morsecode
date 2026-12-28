package main

import (
	"bytes"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"path/filepath"
	"strings"
	"testing"
)

func TestRehearseSavedDJSetReportsStagesAndFallback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, err := djSetFolder()
	if err != nil {
		t.Fatal(err)
	}
	set := savedDJSet{Name: "Rehearsal", VibeID: radio.Presets[0].ID, Length: setDurations[0], Stages: [3]int{2, 4, 2}}
	set.Custom[1] = djSetStage{Minutes: 10, MinEnergy: 3, MaxEnergy: 4, Collection: "missing-collection"}
	if err := saveStateJSON(filepath.Join(dir, set.filename()), set); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := rehearseSavedDJSet("Rehearsal", &out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"Stage 1 · Warm up", "Stage 2 · Peak", "Stage 3 · Cool down", "fallback: automatic station selection"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q from %s", want, text)
		}
	}
}
