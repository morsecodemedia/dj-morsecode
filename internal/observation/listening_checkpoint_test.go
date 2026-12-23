package observation

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeLargeHistory(t testing.TB, count int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history.jsonl")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := bufio.NewWriter(file)
	for range count {
		if _, err := w.WriteString("{\"station\":{\"Kind\":\"tune-confirmed\",\"StationID\":\"fixture\",\"ObservedAt\":\"2026-01-02T12:00:00Z\"}}\n"); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func BenchmarkHistoryStartup100K(b *testing.B) {
	path := writeLargeHistory(b, 100_000)
	b.Run("journal", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_ = openListeningSink(path)
		}
	})
	if err := openListeningSink(path).Checkpoint(); err != nil {
		b.Fatal(err)
	}
	b.Run("checkpoint", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_ = openListeningSink(path)
		}
	})
}

func TestCheckpointInvalidatesAfterInterruptedAppend(t *testing.T) {
	path := writeLargeHistory(t, 50_000)
	s := openListeningSink(path)
	if n := len(s.StationOutcomes()); n != 50_000 {
		t.Fatalf("fixture loaded %d observations", n)
	}
	if err := s.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".checkpoint"); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("\n{\"station\":"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordStation(StationObservation{Kind: StationTuneConfirmed, StationID: "new", ObservedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	recovered := openListeningSink(path)
	events := recovered.StationOutcomes()
	if len(events) != 50_001 || events[len(events)-1].StationID != "new" || recovered.Err() == nil {
		t.Fatalf("interrupted append recovery loaded %d records, error %v", len(events), recovered.Err())
	}
	if err := os.WriteFile(path+".checkpoint", []byte(strings.Repeat("bad", 16)), 0600); err != nil {
		t.Fatal(err)
	}
	if len(openListeningSink(path).StationOutcomes()) != len(events) {
		t.Fatal("invalid checkpoint prevented journal recovery")
	}
}

func TestReviewedHistoryDeletionAndSessionPause(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	s := openListeningSink(path)
	at := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	station := StationObservation{Kind: StationTuneConfirmed, StationID: "fixture", ObservedAt: at}
	if err := s.RecordStation(station); err != nil {
		t.Fatal(err)
	}
	s.Paused = true
	if err := s.RecordStation(station); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordRadioListen(RadioTrackListen{StationID: "fixture", Title: "hidden", PlayedAt: at}); err != nil {
		t.Fatal(err)
	}
	if out := s.StationOutcomes(); len(out) != 1 {
		t.Fatalf("paused session stored another tune: %+v", out)
	}
	s.Paused = false
	window := HistoryRange{From: at.Add(-time.Hour), Until: at.Add(time.Hour), Stations: true}
	old, err := s.PreviewDeletion(window)
	if err != nil || old.Count != 1 {
		t.Fatalf("preview count %d, error %v", old.Count, err)
	}
	station.Kind = StationTuneFailed
	if err := s.RecordStation(station); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyDeletion(old); err == nil {
		t.Fatal("stale deletion went through")
	}
	plan, err := s.PreviewDeletion(window)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyDeletion(plan); err != nil {
		t.Fatal(err)
	}
	reopened := openListeningSink(path)
	if out := reopened.StationOutcomes(); len(out) != 1 || out[0].Kind != StationTuneFailed {
		t.Fatalf("unexpected reopened outcomes: %+v", out)
	}
	if len(reopened.RadioListens()) != 0 {
		t.Fatal("paused track survived restart")
	}
}
