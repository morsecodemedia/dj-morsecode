package observation

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDeletionImpactMatchesReopenedHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	sink := openListeningSink(path)
	now := time.Now()
	for _, event := range []StationObservation{
		{StationID: "old", Kind: StationTuneConfirmed, ObservedAt: now.Add(-7 * 24 * time.Hour)},
		{StationID: "selected", Kind: StationTuneConfirmed, ObservedAt: now},
		{StationID: "failure", Kind: StationTuneFailed, ObservedAt: now},
	} {
		if err := sink.RecordStation(event); err != nil {
			t.Fatal(err)
		}
	}
	impact, err := sink.PreviewDeletionImpact(HistoryRange{From: now.Add(-time.Hour), Until: now.Add(time.Hour), Stations: true})
	if err != nil || impact.Plan.Count != 1 || impact.Before.Stations != 2 || impact.After.Stations != 1 {
		t.Fatalf("%+v %v", impact, err)
	}
	if err := sink.ApplyDeletion(impact.Plan); err != nil {
		t.Fatal(err)
	}
	if reopened := openListeningSink(path); reopened.DeletionViewCounts() != impact.After || len(reopened.StationOutcomes()) != 2 {
		t.Fatalf("%+v", reopened.DeletionViewCounts())
	}
}
