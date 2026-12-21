package main

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestHomeItems(
	t *testing.T,
) {

	expected := []struct {
		label  string
		action controls.Action
	}{
		{
			label:  "Pick a vibe",
			action: controls.ActionOpenVibes,
		},
		{
			label:  "Set a mood",
			action: controls.ActionOpenMoods,
		},
		{
			label:  "Choose a genre",
			action: controls.ActionOpenGenres,
		},
		{
			label:  "Tune a station",
			action: controls.ActionOpenStations,
		},
		{
			label:  "Favorite stations",
			action: controls.ActionOpenFavoriteStations,
		},
		{
			label:  "Play something",
			action: controls.ActionOpenYouTube,
		},
	}

	if len(homeItems) !=
		len(expected) {

		t.Fatalf(
			"expected %d home items, got %d",
			len(expected),
			len(homeItems),
		)
	}

	for i, item := range expected {

		if homeItems[i].Label !=
			item.label {

			t.Errorf(
				"item %d: expected label %q, got %q",
				i,
				item.label,
				homeItems[i].Label,
			)
		}

		if homeItems[i].Action !=
			item.action {

			t.Errorf(
				"item %d: unexpected action %v, got %v",
				i,
				item.action,
				homeItems[i].Action,
			)
		}

	}

}

func TestHomeActiveWhenNothingIsPlaying(
	t *testing.T,
) {

	m := model{}

	if !m.homeActive() {

		t.Fatal(
			"expected home to be active",
		)
	}

}

func TestHomeInactiveWithNowPlaying(
	t *testing.T,
) {

	m := model{
		NowPlaying: "Tame Impala - Loser",
	}

	if m.homeActive() {

		t.Fatal(
			"expected home to be inactive",
		)
	}

}

func TestHomePreviewsSavedListeningHistory(t *testing.T) {
	config := t.TempDir()
	if os.PathSeparator == '\\' {
		t.Setenv("AppData", config)
	} else {
		t.Setenv("HOME", config)
		t.Setenv("XDG_CONFIG_HOME", config)
	}

	saved := observation.OpenUserListeningSink()
	start := time.Date(2026, 12, 21, 19, 0, 0, 0, time.UTC)
	recordStation := func(kind observation.StationKind, id string, minute int) {
		t.Helper()
		if err := saved.RecordStation(observation.StationObservation{
			Kind: kind, StationID: id, ObservedAt: start.Add(time.Duration(minute) * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}

	recordStation(observation.StationTuneConfirmed, "older-station", 0)
	recordStation(observation.StationTuneConfirmed, "z100", 1)
	if err := saved.RecordRadioListen(observation.RadioTrackListen{
		StationID: "z100", Artist: "Fixture Artist", Title: "Radio Song", PlayedAt: start.Add(2 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := saved.RecordMedia(observation.MediaObservation{
		Item: source.MediaItem{
			Kind: source.MediaVideo,
			Ref:  source.ItemRef{Source: source.Source{Kind: source.KindYouTube}, ID: "video", Name: "Curated Song"},
		},
		ObservedAt: start.Add(3 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	recordStation(observation.StationTuneFailed, "failed-station", 4)

	reopened := observation.OpenUserListeningSink()
	if err := reopened.Err(); err != nil {
		t.Fatal(err)
	}
	m := model{Width: 80, Height: 24, ObservationHistory: reopened}
	view := m.View()
	media := strings.Index(view, "Curated Song")
	track := strings.Index(view, "Fixture Artist - Radio Song • Z100")
	station := strings.LastIndex(view, "Z100")
	if !strings.Contains(view, "RECENT LISTENING") || media < 0 || track <= media ||
		station <= track+len("Fixture Artist - Radio Song • ") ||
		strings.Contains(view, "older-station") || strings.Contains(view, "failed-station") {
		t.Fatalf("unexpected recent listening preview:\n%s", view)
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	full := next.(model)
	if !full.ListeningHistoryOpen || !strings.Contains(full.View(), "older-station") || !strings.Contains(full.View(), start.Local().Format("2006-01-02")) {
		t.Fatal("h on Home did not open the full history")
	}
	next, _ = full.Update(tea.KeyMsg{Type: tea.KeyTab})
	filtered := next.(model).View()
	if !strings.Contains(filtered, "Filter Stations") || strings.Contains(filtered, "Curated Song") || strings.Contains(filtered, "Radio Song") {
		t.Fatalf("unexpected station-only history: %s", filtered)
	}
	next, _ = full.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if !strings.Contains(next.(model).View(), "RECENT LISTENING") {
		t.Fatal("Esc did not return to the Home preview")
	}
}
