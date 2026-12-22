package main

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestKeepCookinAndResumeConfirmedProgramming(t *testing.T) {
	setStationImportConfig(t)
	original := radio.Stations
	t.Cleanup(func() { radio.Stations = original })
	radio.Stations = []radio.Station{
		{ID: "session", Name: "Session", StreamURL: "https://example.test/session", Contexts: []string{"focus"}, Energy: 2},
		{ID: "detour", Name: "Detour", StreamURL: "https://example.test/detour", Energy: 2},
		{ID: "forward", Name: "History Forward", StreamURL: "https://example.test/forward", Energy: 2},
		{ID: "quiet", Name: "Too Quiet", StreamURL: "https://example.test/quiet", Contexts: []string{"focus"}, Energy: 1},
		{ID: "alternate", Name: "Alternate", StreamURL: "https://example.test/alternate", Contexts: []string{"focus"}, Energy: 2},
	}
	hidden, err := radio.OpenUserHiddenStations()
	if err != nil {
		t.Fatal(err)
	}
	if err := hidden.Toggle("alternate"); err != nil {
		t.Fatal(err)
	}
	path, _, err := openProgrammedSession()
	if err != nil {
		t.Fatal(err)
	}
	m := model{Player: fixtureLoadPlayer(t), SessionPath: path, HiddenStations: hidden, CurrentStationID: "detour"}
	intent := radio.VibeIntent(radio.Presets[0])
	intent.Criteria.MinEnergy, intent.Criteria.MaxEnergy = 2, 2
	m.ActiveIntent = intent
	now := time.Now()
	m.StationHistory.Add("session", now)
	m.StationHistory.Add("detour", now)
	m.StationHistory.Add("forward", now)
	m.StationHistory.Back()
	m.CommandMode = controls.ModeControls
	next, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	m = next.(model)
	if m.PendingStationID != "session" || !m.StationHistory.CanForward() {
		t.Fatalf("Keep Cookin' requested %q without preserving the pending history cursor", m.PendingStationID)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unconfirmed station should not save a session, stat returned %v", err)
	}
	m, confirmed := m.reconcilePlayback(playbackSnapshot{
		Valid: true, RootID: m.PendingEntryID, Path: radio.Stations[0].StreamURL,
	}, now)
	if !confirmed || m.StationHistory.CanForward() {
		t.Fatal("newly confirmed programmed selection did not replace forward history")
	}

	_, saved, err := openProgrammedSession()
	if err != nil || saved.StationID != "session" || saved.Intent.ID != "focus" ||
		saved.Intent.Criteria.MinEnergy != 2 || saved.Intent.Criteria.MaxEnergy != 2 {
		t.Fatalf("saved intent after reopening: %+v, %v", saved, err)
	}
	reopened := model{SavedSession: saved, Player: m.Player, Width: 72, Height: 24}
	if !strings.Contains(reopened.View(), "Resume Last Session") || reopened.ActiveIntent.Active() {
		t.Fatal("reopened app did not offer an idle resume action")
	}
	resume, _ := reopened.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if resumed := resume.(model); resumed.PendingStationID != "session" || resumed.ActiveIntent.Criteria.MaxEnergy != 2 {
		t.Fatalf("resume requested %q with %+v", resumed.PendingStationID, resumed.ActiveIntent)
	}
	if err := hidden.Toggle("session"); err != nil {
		t.Fatal(err)
	}
	if err := hidden.Toggle("alternate"); err != nil {
		t.Fatal(err)
	}
	reopened.HiddenStations = hidden
	resume, _ = reopened.updateKey(tea.KeyMsg{Type: tea.KeyEnter})
	if resumed := resume.(model); resumed.PendingStationID != "alternate" {
		t.Fatalf("resume requested %q after saved station was hidden", resumed.PendingStationID)
	}
}

func TestPinsReopenAndPreferenceWeightsKeepUnheardStationsEligible(t *testing.T) {
	setStationImportConfig(t)
	pins, err := radio.OpenUserPinnedIntents()
	if err != nil {
		t.Fatal(err)
	}
	m := model{PinnedIntents: pins, VibePickerOpen: true, Width: 72, Height: 24}
	next, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if !strings.Contains(next.(model).View(), "unpin Focus") {
		t.Fatal("pin was not acknowledged in the vibe picker")
	}
	reopened, err := radio.OpenUserPinnedIntents()
	if err != nil {
		t.Fatal(err)
	}
	m = model{PinnedIntents: reopened, Width: 72, Height: 24}
	if !strings.Contains(m.View(), "Favorite vibes and moods") || len(m.pinnedIntents()) != 1 {
		t.Fatal("saved vibe did not reopen on Home")
	}

	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if err := favorites.Toggle("favorite"); err != nil {
		t.Fatal(err)
	}
	candidates := []radio.Station{{ID: "favorite"}, {ID: "qualified"}, {ID: "unheard"}}
	counts := map[string]int{"qualified": 30}
	for ticket, want := range map[int]string{12: "favorite", 25: "qualified", 35: "unheard"} {
		station, ok := weightedStation(candidates, func(station radio.Station) int {
			weight, _ := (stationPreferences{qualified: counts, favorites: favorites}).weight(station)
			return weight
		}, func(total int) int {
			if total != 36 {
				t.Fatalf("preference must stay bounded, got total weight %d", total)
			}
			return ticket
		})
		if !ok || station.ID != want {
			t.Fatalf("draw %d selected %q, want %q", ticket, station.ID, want)
		}
	}
}
