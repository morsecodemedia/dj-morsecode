package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestHistorySearchAndSavedTrackSurviveReopen(t *testing.T) {
	setStationImportConfig(t)
	sink := observation.OpenUserListeningSink()
	start := time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local)
	for _, event := range []observation.RadioTrackListen{
		{StationID: "wxpn", Artist: "Fixture Artist", Title: "Older Tune", PlayedAt: start.Add(-time.Second)},
		{StationID: "wxpn", Artist: "Fixture Artist", Title: "Search Tune", PlayedAt: start.Add(23*time.Hour + 59*time.Minute)},
		{StationID: "wxpn", Artist: "Fixture Artist", Title: "Next Day Tune", PlayedAt: start.AddDate(0, 0, 1)},
	} {
		if err := sink.RecordRadioListen(event); err != nil {
			t.Fatal(err)
		}
	}
	m := model{ObservationHistory: sink, ListeningHistoryOpen: true, Width: 100}
	key := func(text string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)} }
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	state, _ := m.Update(key("/"))
	state, _ = state.Update(key("fixture wxpn from:2026-12-18 to:2026-12-18"))
	state, _ = state.Update(enter)
	results := state.(model).filteredListeningEntries()
	if len(results) != 1 || results[0].Title != "Search Tune" {
		t.Fatalf("date and station/artist filter returned %+v", results)
	}
	state, _ = state.Update(enter)
	state, _ = state.Update(key("f"))
	reopened := observation.OpenUserListeningSink()
	if !reopened.IsTrackSaved("  fixture  artist ", "search tune") {
		t.Fatal("saved track did not reopen with case and spacing normalization")
	}
	if err := reopened.SaveTrack(observation.SavedTrack{Artist: "fixture artist", Title: "search tune", SavedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m = model{ObservationHistory: reopened, CommandMode: controls.ModeInfo, Width: 100}
	state, _ = m.Update(key("b"))
	if !strings.Contains(state.View(), "Search Tune") || len(state.(model).savedTracks()) != 1 {
		t.Fatal("saved tracks picker did not show exactly one bookmark")
	}
	state, _ = state.Update(key("d"))
	if observation.OpenUserListeningSink().HasSavedTracks() {
		t.Fatal("removed bookmark reappeared after restart")
	}
}

func TestListeningTrendsUseQualifiedTracksAndFirstVisits(t *testing.T) {
	setStationImportConfig(t)
	sink := observation.OpenUserListeningSink()
	now := time.Now()
	for _, event := range []observation.StationObservation{
		{StationID: "wxpn", Kind: observation.StationTuneConfirmed, ObservedAt: now.AddDate(0, 0, -12)},
		{StationID: "wxpn", Kind: observation.StationTuneConfirmed, ObservedAt: now.Add(-time.Hour)},
		{StationID: "z100", Kind: observation.StationTuneConfirmed, ObservedAt: now.Add(-time.Hour)},
		{StationID: "failed", Kind: observation.StationTuneFailed, ObservedAt: now.Add(-time.Hour)},
	} {
		if err := sink.RecordStation(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := sink.RecordRadioListen(observation.RadioTrackListen{StationID: "wxpn", Artist: "Fixture Artist", Title: "Track", PlayedAt: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	m := model{ObservationHistory: sink}
	rows := strings.Join(m.trendsRows(now), "\n")
	if !strings.Contains(rows, "Qualified radio tracks 1  •  New stations 1") || !strings.Contains(rows, "Fixture Artist") || strings.Contains(rows, "failed") {
		t.Fatalf("unexpected weekly trends: %s", rows)
	}
	m.TrendsMonth = true
	if rows = strings.Join(m.trendsRows(now), "\n"); !strings.Contains(rows, "New stations 2") {
		t.Fatalf("unexpected monthly trends: %s", rows)
	}
}

func TestCrossStationPreferencesRespectIntentAndExplainSelection(t *testing.T) {
	setStationImportConfig(t)
	original := radio.Stations
	t.Cleanup(func() { radio.Stations = original })
	radio.Stations = []radio.Station{
		{ID: "heard", Name: "Heard", Genre: "Jazz", Tags: []string{"roots"}, Energy: 2},
		{ID: "new", Name: "New", Genre: "Jazz", Tags: []string{"roots"}, Energy: 2},
		{ID: "too-loud", Name: "Too Loud", Genre: "Jazz", Tags: []string{"roots"}, Energy: 5},
	}
	sink := observation.OpenUserListeningSink()
	for _, title := range []string{"First", "Second"} {
		if err := sink.RecordRadioListen(observation.RadioTrackListen{StationID: "heard", Artist: "Artist", Title: title, PlayedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	preferences := buildStationPreferences(sink.RadioListens(), nil)
	if weight, _ := preferences.weight(radio.Stations[1]); weight != 12 {
		t.Fatalf("unheard eligible station weight = %d", weight)
	}
	if weight, _ := preferences.weight(radio.Stations[0]); weight != 12 {
		t.Fatalf("existing station double-counted its own cross-station evidence: %d", weight)
	}
	m := model{ObservationHistory: sink}
	m.StationHistory.Add("new", time.Now())
	m.StationHistory.Add("heard", time.Now())
	intent := radio.GenreIntent("Jazz")
	intent.Criteria.MaxEnergy = 2
	station, reasons, ok := m.chooseProgrammedStation(intent, []string{"heard"})
	if !ok || station.ID != "new" {
		t.Fatalf("ignoring energy/exclusion constraints yielded %q", station.ID)
	}
	text := strings.Join(reasons, "\n")
	for _, want := range []string{"Jazz", "Energy 2/5", "relaxing", "other stations"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in explanation: %s", want, text)
		}
	}
}

func TestTimeOfDaySuggestionUsesExplicitChoicesWithoutAutoplay(t *testing.T) {
	setStationImportConfig(t)
	sink := observation.OpenUserListeningSink()
	now := time.Now()
	for _, day := range []int{-2, -1} {
		if err := sink.RecordIntentChoice(observation.IntentChoice{
			Kind: string(radio.IntentVibe), ID: "focus", ChosenAt: now.AddDate(0, 0, day), LocalHour: now.Local().Hour(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	m := model{ObservationHistory: observation.OpenUserListeningSink(), Player: fixtureLoadPlayer(t), Width: 100}
	if choice := m.suggestedIntent(now.Add(12 * time.Hour)); choice.Active() {
		t.Fatalf("suggested %q in a different part of day", choice.ID)
	}
	items := m.availableHomeItems()
	m.HomeIndex = len(items) - 1
	if items[m.HomeIndex].Intent.ID != "focus" || m.PendingEntryID != 0 ||
		!strings.Contains(m.View(), "Suggested now") {
		t.Fatal("saved choices did not produce an idle Home suggestion")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	programmed := next.(model)
	if programmed.PendingEntryID == 0 || programmed.ActiveIntent.ID != "focus" {
		t.Fatal("selecting suggestion did not start a programmed session")
	}
	if count := len(observation.OpenUserListeningSink().IntentChoices()); count != 2 {
		t.Fatalf("suggestion fed back into explicit choices, got %d", count)
	}
	m.VibePickerOpen = true
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	persisted := observation.OpenUserListeningSink().IntentChoices()
	if next.(model).PendingEntryID == 0 || len(persisted) != 3 || persisted[2].ID != "focus" {
		t.Fatal("the explicit vibe picker did not record its choice")
	}
}
