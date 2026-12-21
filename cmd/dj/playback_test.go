package main

import (
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestReconcilePlaybackAttributesOnlyTheRequestedEntry(t *testing.T) {
	now := time.Now()
	sink := observation.NewMemorySink()
	media := source.MediaItem{Kind: source.MediaVideo, Ref: source.ItemRef{ID: "song", Source: source.Source{Kind: source.KindYouTube}}}
	m := model{
		ObservationService: observation.NewService(observation.NewRecorder(), sink),
		PendingEntryID:     3, PendingMedia: media, PendingSince: now,
	}
	for _, root := range []int64{1, 2} {
		var playing bool
		m, playing = m.reconcilePlayback(playbackSnapshot{Valid: true, RootID: root, Path: "old stream"}, now)
		if playing || len(sink.Media()) != 0 {
			t.Fatal("recorded playback from a superseded load")
		}
	}
	m, playing := m.reconcilePlayback(playbackSnapshot{Valid: true, RootID: 3, EntryID: 4, Path: "redirect"}, now)
	if !playing || len(sink.Media()) != 1 || sink.Media()[0].Item.Ref.ID != "song" {
		t.Fatal("failed to record confirmed redirected media")
	}
	m, playing = m.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true}, now)
	if playing || !m.homeActive() || m.SourceMedia.Valid() {
		t.Fatal("ended media should return to Home")
	}
}

func TestSupersededStationCannotConfirmOrAdvanceNavigation(t *testing.T) {
	now := time.Now()
	sink := observation.NewMemorySink()
	m := model{
		ObservationService: observation.NewService(observation.NewRecorder(), sink),
		PendingEntryID:     3, PendingStationID: "second", PendingSince: now,
	}
	m.StationHistory.Add("first", now)
	m.StationHistory.Add("second", now)
	m.StationHistory.Add("third", now)
	history := m.StationHistory
	history.Back()
	m.PendingNavigation = &history

	m, playing := m.reconcilePlayback(playbackSnapshot{Valid: true, RootID: 2, Path: "other station"}, now)
	current, _ := m.StationHistory.Current()
	if playing || len(sink.Stations()) != 0 || current.StationID != "third" {
		t.Fatal("superseded entry changed station history")
	}
	m, playing = m.reconcilePlayback(playbackSnapshot{Valid: true, RootID: 3, EntryID: 4, Path: "redirected"}, now)
	current, _ = m.StationHistory.Current()
	if !playing || current.StationID != "second" || !m.StationHistory.CanForward() ||
		len(sink.Stations()) != 1 || sink.Stations()[0].Kind != observation.StationTuneConfirmed {
		t.Fatal("confirmation did not commit the navigation cursor and station outcome")
	}
}
