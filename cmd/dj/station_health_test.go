package main

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestStationHealthAcrossLaunches(t *testing.T) {
	config := t.TempDir()
	switch {
	case os.PathSeparator == '\\':
		t.Setenv("AppData", config)
	default:
		t.Setenv("HOME", config)
		t.Setenv("XDG_CONFIG_HOME", config)
	}

	newSession := func() model {
		sink := observation.OpenUserListeningSink()
		return model{
			Width: 100, Height: 24,
			ObservationHistory: sink,
			ObservationService: observation.NewService(observation.NewRecorder(), sink),
		}
	}
	now := time.Now()
	station := &radio.Stations[0]
	session := newSession()

	for attempt := 0; attempt < radio.StationHealthWarningThreshold; attempt++ {
		if attempt == 2 {
			session = newSession()
		}
		session.observeStation(observation.StationTuneRequested, station.ID)
		session.PendingEntryID = 1
		session.PendingStationID = station.ID
		session.PendingSince = now
		now = now.Add(stationTuneGracePeriod)

		// A paused tune remains pending and gets time to start after resuming.
		session, _ = session.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true, Paused: true}, now)
		if session.PendingStationID != station.ID || !session.PendingSince.Equal(now) {
			t.Fatalf("paused tune lost its pending attempt or grace period")
		}
		session, _ = session.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true}, now)
		if session.PendingStationID != station.ID {
			t.Fatal("tune failed immediately after resuming")
		}

		now = now.Add(stationTuneGracePeriod)
		session, _ = session.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true}, now)
		session, _ = session.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true}, now.Add(time.Second))
		if count := len(session.ObservationHistory.StationOutcomes()); count != attempt+1 {
			t.Fatalf("after attempt %d, got %d outcomes", attempt+1, count)
		}
	}
	session = newSession()
	openHealth := func(m model) model {
		info, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
		health, _ := info.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
		return health.(model)
	}
	session = openHealth(session)
	view := session.View()
	if !strings.Contains(view, "STATION HEALTH") || !strings.Contains(view, station.Name) ||
		!strings.Contains(view, "5 failed tunes") || len(session.listeningEntries()) != 0 {
		t.Fatalf("unexpected station health view: %s", view)
	}
	session.observeStation(observation.StationTuneRequested, station.ID)
	session.PendingEntryID = 1
	session.PendingStationID = station.ID
	session.PendingSince = now
	session, _ = session.reconcilePlayback(playbackSnapshot{Valid: true, RootID: 1, Path: station.StreamURL}, now)
	session = openHealth(newSession())
	if view := session.View(); !strings.Contains(view, "No stations with 5 consecutive failed tunes.") {
		t.Fatalf("confirmed tune did not clear warning: %s", view)
	}
	if len(session.ObservationHistory.StationOutcomes()) != 6 || len(session.listeningEntries()) != 1 {
		t.Fatal("recovery should preserve prior failure outcomes and create one listening entry")
	}
}
