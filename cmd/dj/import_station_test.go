package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestImportStationReviewsRedirectedStreamAndSavesEdits(t *testing.T) {
	setStationImportConfig(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/original" {
			http.Redirect(w, r, "/live", http.StatusFound)
			return
		}
		if r.Header.Get("Icy-MetaData") != "1" {
			t.Error("metadata was not requested")
		}
		w.Header().Set("Icy-Name", "Fixture Radio")
		w.Header().Set("Icy-Genre", "unknown descriptor, ambient")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var out bytes.Buffer
	address := server.URL + "/original"
	if err := importStation(address, strings.NewReader("e\nRenamed Radio\nrock\ns\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Genre Ambient") || !strings.Contains(out.String(), "Genre Rock") {
		t.Fatalf("expected preview to show the proposal and the edit:\n%s", &out)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	if len(stations) != len(radio.Stations)+1 {
		t.Fatalf("expected one newly saved station, got %d", len(stations)-len(radio.Stations))
	}
	station := stations[len(stations)-1]
	if station.ID != "renamed-radio" || station.Name != "Renamed Radio" || station.Genre != "Rock" ||
		station.StreamURL != address || station.ImportedFrom != address || len(station.Moods) != 0 || station.Energy != 0 {
		t.Fatalf("unexpected saved station: %+v", station)
	}

	if err := importStation(address, strings.NewReader("s\n"), &out); err == nil || !strings.Contains(err.Error(), "already in the catalog") {
		t.Fatalf("expected a duplicate stream error, got %v", err)
	}
}

func TestImportStationCanDiscardFallbackWithoutWriting(t *testing.T) {
	setStationImportConfig(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	var out bytes.Buffer
	if err := importStation(server.URL, strings.NewReader("\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "metadata unavailable") || !strings.Contains(out.String(), "Genre unspecified") {
		t.Fatalf("expected a preview with missing metadata:\n%s", &out)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Stations()) != len(radio.Stations) {
		t.Fatal("discard saved a station")
	}
}

func TestProposedStationGenreLeavesAmbiguousAndUnknownGenresBlank(t *testing.T) {
	stations := []radio.Station{{Genre: "Ambient"}, {Genre: "Hard Rock"}, {Genre: "Rock"}}
	for declared, want := range map[string]string{
		" ambient ":                     "Ambient",
		"Hard Rock | radio":             "Hard Rock",
		"rock/ambient":                  "",
		"unrecognized station category": "",
		"AMBIENT, Ambient":              "Ambient",
	} {
		if got := proposedStationGenre(declared, stations); got != want {
			t.Errorf("genre from %q = %q, want %q", declared, got, want)
		}
	}
}

func setStationImportConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
}
