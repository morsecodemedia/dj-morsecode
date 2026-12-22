package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestTrackDetailsShowUserLyricsAndEnrichmentPreservesThem(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DJ_MORSECODE_LRC_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "Artist - Track.lrc"), []byte("[00:01.00]Fixture line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	next, _ := (model{}).startTrack(playbackTrack{
		Track: metadata.NowPlaying{Artist: "Artist", Title: "Track", Valid: true}, TrackID: "current",
	}, true)
	m := next.(model)
	next, _ = m.updateEnrichment(enrichmentMsg{
		TrackID: "current", Status: metadata.MatchAccepted, Match: metadata.EnrichmentMatch{Duration: time.Minute},
	})
	m = next.(model)
	rows := strings.Join(m.trackDetailsRows(), "\n")
	if m.LyricsState != lyricsUser || !strings.Contains(rows, "User-managed local LRC") || !strings.Contains(rows, "Synchronized") {
		t.Fatalf("local lyrics or their provenance were lost: %s", rows)
	}
}

func TestAssistedImportPersistsEvidenceOnlyForReviewedFields(t *testing.T) {
	setStationImportConfig(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/home" {
			_, _ = w.Write([]byte("<title>Focus programming with mellow music</title>"))
			return
		}
		w.Header().Set("Icy-Name", "Fixture with evidence")
		w.Header().Set("Icy-Genre", "Ambient")
		w.Header().Set("Icy-Description", "Calm ambient music")
	}))
	defer server.Close()
	var out bytes.Buffer
	if err := importStationWithHomepage(server.URL+"/stream", server.URL+"/home", strings.NewReader("g\nRock\nm\n-\ns\n"), &out); err != nil {
		t.Fatal(err)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	station := stations[len(stations)-1]
	for _, expected := range []string{`"Ambient" from ICY genre`, `"focus" from Homepage title and description`, `"Rock" from Manual review`} {
		if !strings.Contains(out.String(), expected) {
			t.Fatalf("preview lacks %s:\n%s", expected, out.String())
		}
	}
	if station.Genre != "Rock" || len(station.Moods) != 0 || !slices.Contains(station.Contexts, "focus") ||
		len(station.ClassificationEvidence["moods"]) != 0 || station.ClassificationEvidence["genre"][0].Source != "Manual review" {
		t.Fatalf("unexpected saved classification: %+v", station)
	}
}

func TestQueueReordersLocalAndCuratedMediaAndAdvancesOnlyOnMatchingEnd(t *testing.T) {
	setStationImportConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Audio.flac"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := (library.MediaCatalog{Directory: root}).Items(context.Background())
	if err != nil || len(items) != 1 {
		t.Fatalf("local catalog: %+v, %v", items, err)
	}
	remote := source.MediaItem{
		Kind: source.MediaVideo,
		Ref:  source.ItemRef{Source: source.Source{Kind: source.KindYouTube}, URI: "https://example.test/curated", Name: "Curated"},
	}
	queuePath, _, err := openMediaQueue()
	if err != nil {
		t.Fatal(err)
	}
	m := model{Player: fixtureLoadPlayer(t), MusicDirectory: root, MediaQueueOpen: true, MediaQueuePath: queuePath}
	m = m.enqueueMedia(items[0]).enqueueMedia(remote).enqueueMedia(items[0])
	m = m.updateMediaQueue("j").updateMediaQueue("[").updateMediaQueue("j").updateMediaQueue("d")
	if len(m.MediaQueue) != 2 || m.MediaQueue[0] != remote {
		t.Fatalf("reorder or remove selected the wrong item: %+v", m.MediaQueue)
	}
	_, restored, err := openMediaQueue()
	if err != nil || !slices.Equal(restored, []source.MediaItem{remote, items[0]}) {
		t.Fatalf("queue after restart: %+v, %v", restored, err)
	}
	m = model{Player: m.Player, MusicDirectory: root, MediaQueueOpen: true, MediaQueuePath: queuePath, MediaQueue: restored}
	if m.PendingMedia.Valid() {
		t.Fatal("restored queue started playback")
	}
	m = m.updateMediaQueue("enter")
	if m.PendingMedia != remote || len(m.MediaQueue) != 1 {
		t.Fatal("explicit queue start did not load the head")
	}
	now := time.Now()
	entry := m.PendingEntryID
	m, _ = m.reconcilePlayback(playbackSnapshot{Valid: true, RootID: entry, Path: remote.Ref.URI}, now)
	stale := playbackSnapshot{Valid: true, IsIdle: true, MediaEnd: mpv.PlaybackEnd{RootID: entry + 10, Reason: "eof"}}
	m, _ = m.reconcilePlayback(stale, now)
	if len(m.MediaQueue) != 1 || m.PendingEntryID != 0 {
		t.Fatal("stale end-file advanced the queue")
	}
	stale.MediaEnd.RootID = entry
	m, _ = m.reconcilePlayback(stale, now)
	if m.PendingMedia != items[0] || len(m.MediaQueue) != 0 {
		t.Fatal("confirmed media ending did not load the next local track")
	}

	if _, upcoming, err := openMediaQueue(); err != nil || len(upcoming) != 0 {
		t.Fatalf("completed queue after restart: %+v, %v", upcoming, err)
	}
	m = m.enqueueMedia(remote)
	next, _ := m.applyControlAction(controls.ActionStopPlayback)
	m = next.(model)
	stale.MediaEnd.RootID = entry + 1
	m, _ = m.reconcilePlayback(stale, now)
	if len(m.MediaQueue) != 1 || m.PendingEntryID != 0 {
		t.Fatal("Stop should keep the queue idle")
	}
}

func TestSavedTrackKeepsPlayableSourceAcrossRestart(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaVideo, Ref: source.ItemRef{
		Source: source.Source{Kind: source.KindYouTube}, URI: "https://example.test/video", Name: "Track",
	}}
	m := model{ObservationHistory: observation.OpenUserListeningSink()}
	m = m.saveTrack("Artist", "Track", source.MediaItem{})
	m = m.saveTrack("Artist", "Track", item)
	m = m.saveTrack("Other Artist", "Radio Track", source.MediaItem{})
	restarted := model{ObservationHistory: observation.OpenUserListeningSink(), Player: fixtureLoadPlayer(t), SavedTracksOpen: true, SavedTracksIndex: 1}
	tracks := restarted.savedTracks()
	if len(tracks) != 2 || tracks[0].Media.Valid() || tracks[1].Media != item {
		t.Fatalf("unexpected restored bookmarks: %+v", tracks)
	}
	next, _ := restarted.updateSavedTracks("a")
	if queue := next.(model).MediaQueue; !slices.Equal(queue, []source.MediaItem{item}) {
		t.Fatalf("saved track queue: %+v", queue)
	}
	next, _ = restarted.updateSavedTracks("enter")
	if next.(model).PendingMedia != item {
		t.Fatal("saved track did not start playback")
	}
}
