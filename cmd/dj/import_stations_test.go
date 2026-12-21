package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestImportStationsSavesOnlyApprovedEntries(t *testing.T) {
	config := t.TempDir()
	t.Setenv("HOME", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("AppData", config)
	path := filepath.Join(config, "stations.m3u")
	data := "#EXTM3U\n#EXTINF:-1,First\nhttps://example.test/first\n#EXTINF:-1,Second\nhttps://example.test/second\nhttps://example.test/second\nfile:///tmp/invalid\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := importStations(path, strings.NewReader("2\n"), &out); err != nil {
		t.Fatal(err)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	if len(stations) != len(radio.Stations)+1 || stations[len(stations)-1].ID != "second" ||
		stations[len(stations)-1].ImportedFrom != path || !strings.Contains(out.String(), "Skipped duplicate") ||
		!strings.Contains(out.String(), "Skipped invalid") {
		t.Fatalf("unexpected review %q or saved catalog %+v", out.String(), stations)
	}
}
