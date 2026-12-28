package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadAudiobookPartProgressLegacyAndTimestamps(t *testing.T) {
	file := filepath.Join(t.TempDir(), "parts.json")
	if err := os.WriteFile(file, []byte(`{"book":"part-2"}`), 0600); err != nil {
		t.Fatal(err)
	}
	legacy, err := readAudiobookPartProgress(file)
	if err != nil || legacy["book"].Checkpoint != "part-2" {
		t.Fatalf("legacy read = %#v, %v", legacy, err)
	}
	want := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	modern := map[string]audiobookPartProgress{"book": {Checkpoint: "part-3", Completed: map[string]time.Time{"part-2": want}}}
	if err := saveStateJSON(file, modern); err != nil {
		t.Fatal(err)
	}
	got, err := readAudiobookPartProgress(file)
	if err != nil || !got["book"].Completed["part-2"].Equal(want) {
		t.Fatalf("modern read = %#v, %v", got, err)
	}
}
