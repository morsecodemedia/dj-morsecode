package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSavedMomentCollectionFixtureAndSave(t *testing.T) {
	var fixture savedMomentCollection
	data, err := os.ReadFile("testdata/saved-moment-collection.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	available := []mediaBookmark{{File: "moment-001.json"}, {File: "moment-002.json"}}
	fixture.Moments = []string{savedMomentCollectionID(available[0]), savedMomentCollectionID(available[1])}
	dir := t.TempDir()
	if err := saveSavedMomentCollection(dir, fixture, available); err != nil {
		t.Fatal(err)
	}
	got, err := readSavedMomentCollections(dir)
	if err != nil || len(got) != 1 || got[0].Name != "Road Trip" || len(got[0].Moments) != 2 {
		t.Fatalf("collection round trip failed: %#v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, fixture.filename())); err != nil {
		t.Fatal(err)
	}
}

func TestSaveSavedMomentCollectionRequiresExistingUniqueMoments(t *testing.T) {
	available := []mediaBookmark{{File: "moment-001.json"}}
	for _, ids := range [][]string{{"missing.json"}, {savedMomentCollectionID(available[0]), savedMomentCollectionID(available[0])}} {
		if err := saveSavedMomentCollection(t.TempDir(), savedMomentCollection{Name: "Road Trip", Moments: ids}, available); err == nil {
			t.Fatalf("accepted invalid IDs: %#v", ids)
		}
	}
}
