package radio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogOverridesWithoutChangingIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stations.json")
	original := []byte(`[{"id":"base","name":"Renamed","stream_url":"https://example.test/new"}]`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	builtins := []Station{{ID: "base", Name: "Original", StreamURL: "https://example.test/old", Genre: "Jazz", Energy: 2, Tags: []string{"instrumental"}}}
	catalog, err := LoadCatalog(path, builtins)
	if err != nil {
		t.Fatal(err)
	}
	station := catalog.Stations()[0]
	if station.ID != "base" || station.Name != "Renamed" || station.Genre != "Jazz" || station.Energy != 2 || len(station.Tags) != 1 {
		t.Fatalf("lost built-in fields: %+v", station)
	}
	if err := catalog.Add([]Station{{ID: "another", Name: "Another", StreamURL: "https://example.test/new"}}); err == nil {
		t.Fatal("duplicate stream should be rejected")
	}
	if err := catalog.Add([]Station{{ID: "another", Name: "Another", StreamURL: "https://example.test/another"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Add([]Station{{ID: "third", Name: "Third", StreamURL: "https://example.test/third"}}); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("should preserve concurrent edits, got %v", err)
	}
}
