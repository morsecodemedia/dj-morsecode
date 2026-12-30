package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestRadioInterludeSurvivesQueueAndApplicationRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	m := model{MediaQueuePath: path}
	m = m.storeRadioInterlude(radioInterlude{StationID: "z100"})
	saved, err := readRadioInterlude(path)
	if err != nil || saved.Revision == "" || saved.Interlude.Ready || saved.Interlude.StationID != "z100" {
		t.Fatalf("unexpected suspended return: %+v, %v", saved, err)
	}
	restarted := model{MediaQueuePath: path, RadioInterlude: saved.Interlude, RadioInterludeRevision: saved.Revision}
	restarted = restarted.finishRadioInterlude()
	if !slices.Contains(restarted.homeLabels(), "Resume radio") {
		t.Fatal("radio return missing after completing the restarted queue")
	}
	stale := m.clearRadioInterlude()
	if stale.PlaybackStatus == "" {
		t.Fatal("stale session cleared a newer return")
	}
	saved, err = readRadioInterlude(path)
	if err != nil || !saved.Interlude.Ready {
		t.Fatalf("finished return missing from storage: %+v, %v", saved, err)
	}
	restarted = restarted.clearRadioInterlude()
	cleared, err := readRadioInterlude(path)
	if err != nil || cleared.Revision != "" || restarted.RadioInterlude.StationID != "" {
		t.Fatalf("radio return was not cleared: %+v, %v", cleared, err)
	}
}
