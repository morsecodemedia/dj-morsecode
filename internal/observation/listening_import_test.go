package observation

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestImportListeningHistoryPreviewAndReplay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	now := time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC)
	source := []listeningRecord{
		{Track: &RadioTrackListen{StationID: "s", Artist: "Fixture", Title: "Current", PlayedAt: now}},
		{Track: &RadioTrackListen{StationID: "s", Artist: "Fixture", Title: "Earlier", PlayedAt: now.Add(-time.Hour)}},
		{Station: &StationObservation{StationID: "s", Kind: StationTuneConfirmed, ObservedAt: now}},
	}
	var buf bytes.Buffer
	for _, event := range source {
		if err := json.NewEncoder(&buf).Encode(event); err != nil {
			t.Fatal(err)
		}
	}
	window := HistoryRange{From: now.Add(-time.Minute), Until: now.Add(time.Minute), Tracks: true}
	sink := openListeningSink(path)
	if got, err := sink.ImportListeningHistory(bytes.NewReader(buf.Bytes()), window, false); got != 1 || err != nil {
		t.Fatalf("preview=%d, %v", got, err)
	}
	if got := openListeningSink(path).RadioListens(); len(got) != 0 {
		t.Fatalf("preview wrote %v", got)
	}
	if got, err := sink.ImportListeningHistory(bytes.NewReader(buf.Bytes()), window, true); got != 1 || err != nil {
		t.Fatalf("apply=%d, %v", got, err)
	}
	sink = openListeningSink(path)
	if got := sink.RadioListens(); len(got) != 1 || got[0].Title != "Current" {
		t.Fatalf("initialized=%v", got)
	}
	if got, err := sink.ImportListeningHistory(bytes.NewReader(buf.Bytes()), window, true); got != 0 || err != nil {
		t.Fatalf("replay=%d, %v", got, err)
	}
}
