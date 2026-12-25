package main

import (
	"bytes"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestPortableCollectionPreviewsAndImportsMissingStation(t *testing.T) {
	setStationImportConfig(t)
	path := filepath.Join(t.TempDir(), "collection.json")
	station := radio.Station{ID: "roadmap-station", Name: "Portable fixture", StreamURL: "https://example.com/fixture"}
	collection := stationCollection{Name: "Portable collection", IDs: []string{station.ID}}
	if err := saveStateJSON(path, portableStationCollection{Version: 1, Collection: collection, Stations: []radio.Station{station}}); err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	if err := importStationCollection(path, strings.NewReader("no\n"), &preview); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.String(), "Add to local catalog") {
		t.Fatal(preview.String())
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil || slices.ContainsFunc(catalog.Stations(), func(item radio.Station) bool { return item.ID == station.ID }) {
		t.Fatalf("preview changed catalog: %v", err)
	}
	if err := importStationCollection(path, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	catalog, err = radio.OpenUserCatalog()
	if err != nil || !slices.ContainsFunc(catalog.Stations(), func(item radio.Station) bool { return item.ID == station.ID }) {
		t.Fatalf("missing saved station: %v", err)
	}
	dir, err := stationCollectionsDir()
	if err != nil {
		t.Fatal(err)
	}
	collections, err := readStationCollections(dir)
	if err != nil || len(collections) != 1 || !slices.Equal(collections[0].IDs, collection.IDs) {
		t.Fatalf("reopened collection: %v, %v", collections, err)
	}
}
