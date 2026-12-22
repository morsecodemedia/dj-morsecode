package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestDiagnosticsOmitCredentialsAndPrivatePaths(t *testing.T) {
	t.Setenv("LASTFM_API_KEY", "test-provider-secret")
	m := model{LastPlayback: playbackSnapshot{Path: "/personal/private/audio.flac", Valid: true,
		Error:    "https://listener:password@example.test/stream?secret=other-secret",
		Metadata: map[string]string{"token": "hidden-token", "other": "test-provider-secret"},
	}}
	inspector := strings.Join(m.playbackInspectorRows(), "\n")
	for _, value := range []string{"password", "other-secret", "hidden-token", "test-provider-secret", "example.test"} {
		if strings.Contains(inspector, value) {
			t.Fatalf("inspector retained %q", value)
		}
	}
	if strings.Contains(m.diagnosticReport(), "/personal") {
		t.Fatal("exported diagnostic retained a local path")
	}
}

func TestPortableImportRequiresReviewAndPreservesLocalFavorites(t *testing.T) {
	setStationImportConfig(t)
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"Version":1,"Favorites":["example-station"],"Pinned":["vibe-focus"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if err = favorites.Toggle("existing"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = importState(path, strings.NewReader("\n"), &out); err != nil {
		t.Fatal(err)
	}
	favorites, err = radio.OpenUserFavorites()
	if err != nil || favorites.Contains("example-station") {
		t.Fatal("imported without approval")
	}
	if err = importState(path, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatal(err)
	}
	favorites, err = radio.OpenUserFavorites()
	if err != nil || !favorites.Contains("existing") || !favorites.Contains("example-station") {
		t.Fatal("did not merge favorites")
	}
	export := filepath.Join(t.TempDir(), "export.json")
	if err = exportState(export); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(export)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("export permissions: %v %v", info, err)
	}
}

func TestDJSetPreviewAndExpiry(t *testing.T) {
	now := time.Now()
	m := model{Player: fixtureLoadPlayer(t)}
	preview, _ := m.applyControlAction(controls.ActionDJSet)
	m = preview.(model)
	if !strings.Contains(m.renderDJSet(), "Cool down") {
		t.Fatal("set preview does not show the arc")
	}
	intent := radio.VibeIntent(radio.Presets[0])
	m.ActiveIntent = intent
	m.DJSet = djSet{Intent: intent, Started: now.Add(-time.Hour)}
	m, changed := m.advanceDJSet(now)
	if !changed || m.DJSet.active() || m.ActiveIntent.Active() {
		t.Fatal("expired set did not stop")
	}
}

func TestSourceSearchReturnsHistoryAndStationResults(t *testing.T) {
	setStationImportConfig(t)
	original := radio.Stations
	t.Cleanup(func() { radio.Stations = original })
	radio.Stations = []radio.Station{{ID: "ambient", Name: "Ambient Fixture", Genre: "Ambient"}}
	sink := observation.OpenUserListeningSink()
	if err := sink.RecordStation(observation.StationObservation{StationID: "ambient", ObservedAt: time.Now(), Kind: observation.StationTuneConfirmed}); err != nil {
		t.Fatal(err)
	}
	m := model{ObservationHistory: sink}.openDiscovery()
	m.Discovery.Query = "ambient fixture"
	next, _ := m.updateDiscoveryKey(tea.KeyMsg{Type: tea.KeyEnter})
	rows := next.(model).Discovery.Rows
	if len(rows) != 2 || rows[0].Station != "ambient" || rows[1].History == nil {
		t.Fatalf("search yielded %+v", rows)
	}
}
