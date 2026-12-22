package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestConfirmedStationDropTriesBackupAndPreservesIntent(t *testing.T) {
	now := time.Now()
	station := radio.Station{ID: "fixture", StreamURL: "https://example.test/main", BackupURLs: []string{"https://example.test/backup"}}
	sink := observation.NewMemorySink()
	m := model{Player: fixtureLoadPlayer(t), ActiveIntent: radio.GenreIntent("Jazz"),
		ObservationService: observation.NewService(observation.NewRecorder(), sink)}
	m, started := m.loadStation(station)
	if !started {
		t.Fatal("primary did not load")
	}
	m, playing := m.reconcilePlayback(playbackSnapshot{Valid: true, RootID: m.PendingEntryID, Path: station.StreamURL}, now)
	if !playing {
		t.Fatal("primary did not confirm")
	}
	drop := playbackSnapshot{Valid: true, IsIdle: true}
	m, _ = m.reconcilePlayback(drop, now.Add(time.Second))
	if m.PendingEntryID != 0 {
		t.Fatal("transient idle triggered recovery")
	}
	paused := drop
	paused.Paused = true
	m, _ = m.reconcilePlayback(paused, now.Add(2*stationDropGracePeriod))
	if m.PendingEntryID != 0 || m.CurrentStationID != station.ID {
		t.Fatal("pause triggered recovery")
	}
	now = now.Add(3 * stationDropGracePeriod)
	m, _ = m.reconcilePlayback(drop, now)
	m, _ = m.reconcilePlayback(drop, now.Add(stationDropGracePeriod))
	if !m.RecoveringStation || m.PendingStationID != station.ID || m.StationEndpoint != station.BackupURLs[0] {
		t.Fatalf("expected same-station backup, got %q at %q", m.PendingStationID, m.StationEndpoint)
	}
	backup := playbackSnapshot{Valid: true, RootID: m.PendingEntryID, Path: m.StationEndpoint}
	m, playing = m.reconcilePlayback(backup, now.Add(stationDropGracePeriod+time.Second))
	if !playing || m.CurrentStationID != station.ID || m.ActiveIntent.ID != "Jazz" || len(sink.Stations()) != 2 {
		t.Fatal("backup did not preserve station and intent with a single tune outcome")
	}
	events := strings.Join(m.playbackInspectorRows(), "\n")
	for _, want := range []string{"interrupted after playback started", "playing  " + station.BackupURLs[0]} {
		if !strings.Contains(events, want) {
			t.Fatalf("missing %q in endpoint diagnostics", want)
		}
	}

	stopped, _ := m.applyControlAction(controls.ActionStopPlayback)
	afterStop, _ := stopped.(model).reconcilePlayback(drop, now.Add(10*stationDropGracePeriod))
	if afterStop.PendingEntryID != 0 || afterStop.CurrentStationID != "" {
		t.Fatal("recovery restarted after Stop")
	}
}

func TestSwitchStationSupersedesPendingRecovery(t *testing.T) {
	now := time.Now()
	m := model{Player: fixtureLoadPlayer(t), PendingEntryID: 77, PendingStationID: "old",
		StationEndpoint: "https://example.test/backup", RecoveringStation: true, PendingSince: now}
	next, started := m.loadStation(radio.Station{ID: "new", StreamURL: "https://example.test/new"})
	if !started || next.RecoveringStation {
		t.Fatal("switching stations retained the old recovery")
	}
	next, playing := next.reconcilePlayback(playbackSnapshot{Valid: true, RootID: 77, Path: m.StationEndpoint}, now)
	if playing || next.PendingStationID != "new" {
		t.Fatal("old recovery confirmed after switch")
	}
}

func TestExhaustedStationRecoveryResumesOnlyProgrammedSessions(t *testing.T) {
	now := time.Now()
	for _, programmed := range []bool{false, true} {
		other := radio.Stations[0]
		m := model{Player: fixtureLoadPlayer(t), PlayingEntryID: 1, CurrentStationID: "dropped",
			StationEndpoint: "https://example.test/dropped", StationIdleSince: now}
		if programmed {
			m.ActiveIntent = radio.GenreIntent(other.Genre)
		}
		m, _ = m.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true}, now.Add(stationDropGracePeriod))
		if !programmed && m.PendingEntryID != 0 {
			t.Fatal("manual station recovered by switching stations")
		}
		if programmed {
			station, ok := radio.Find(m.PendingStationID)
			if !ok || !m.ActiveIntent.Criteria.Matches(*station) {
				t.Fatal("programmed recovery failed to find an eligible station")
			}
		}
	}
}

func TestRepairChecksThenPersistsPrimaryEndpoint(t *testing.T) {
	setStationImportConfig(t)
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Add([]radio.Station{{ID: "repair-fixture", Name: "Fixture", StreamURL: "https://example.test/broken", Genre: "Jazz", BackupURLs: []string{"https://example.test/backup"}}}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
	}))
	defer server.Close()
	original := radio.Stations
	t.Cleanup(func() { radio.Stations = original })
	sink := observation.OpenUserListeningSink()
	for range radio.StationHealthWarningThreshold {
		if err := sink.RecordStation(observation.StationObservation{StationID: "repair-fixture", Kind: observation.StationTuneFailed, ObservedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	m := model{StationHealthOpen: true, ObservationHistory: sink}
	opened, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = opened.(model)
	m.StationRepair.Input = server.URL + "/new"
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	checking, check := m.updateKey(enter)
	review, _ := checking.Update(check())
	if !strings.Contains(review.View(), "save replacement") {
		t.Fatalf("missing confirmation screen: %s", review.View())
	}
	reopened, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	find := func(catalog *radio.Catalog) radio.Station {
		for _, station := range catalog.Stations() {
			if station.ID == "repair-fixture" {
				return station
			}
		}
		t.Fatal("repaired station lost its ID")
		return radio.Station{}
	}
	if find(reopened).StreamURL != "https://example.test/broken" {
		t.Fatal("probe saved before confirmation")
	}
	saved, _ := review.Update(enter)
	reopened, err = radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	station := find(reopened)
	if station.StreamURL != server.URL+"/new" || station.Genre != "Jazz" ||
		!slices.Equal(station.BackupURLs, []string{"https://example.test/backup"}) ||
		len(saved.(model).stationHealthWarnings()) != 1 {
		t.Fatalf("repair failed to preserve catalog identity and health: %+v", station)
	}
}

func TestStationSearchAndAuditDuplicateReview(t *testing.T) {
	setStationImportConfig(t)
	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if err := favorites.Toggle("wxpn"); err != nil {
		t.Fatal(err)
	}
	m := model{StationPickerOpen: true, Favorites: favorites, FavoriteStationsOnly: true}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("eclectic roots")})
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	matches := next.(model).stationPickerItems()
	if len(matches) != 1 || matches[0].ID != "wxpn" {
		t.Fatalf("search did not match favorite by genre and tag: %v", matches)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/stream", http.StatusFound)
		}
	}))
	defer server.Close()
	var out bytes.Buffer
	catalog := []radio.Station{
		{ID: "one", StreamURL: server.URL + "/stream"},
		{ID: "two", StreamURL: server.URL + "/stream"},
		{ID: "three", StreamURL: server.URL + "/redirect"},
	}
	if err := auditStations(catalog, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Review shared configured URL", "one, two", "Review shared redirect destination", "one, three, two"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q from audit: %s", want, out.String())
		}
	}
}
