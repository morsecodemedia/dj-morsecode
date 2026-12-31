package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func smokeWAV() []byte {
	const dataSize = 16000
	data := make([]byte, 44+dataSize)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 8000)
	binary.LittleEndian.PutUint32(data[28:], 16000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], dataSize)
	return data
}

func TestLiveMPVQueueAndStationFallback(t *testing.T) {
	if os.Getenv("DJ_TEST_LIVE_MPV") != "1" {
		t.Skip("set DJ_TEST_LIVE_MPV=1 to run the real player fixture")
	}
	setStationImportConfig(t)
	config := t.TempDir()
	t.Setenv("MPV_HOME", config)
	if err := os.WriteFile(filepath.Join(config, "mpv.conf"), []byte("ao=null\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("", "dj-mpv-smoke-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	for _, name := range []string{"first.wav", "second.wav"} {
		if err := os.WriteFile(filepath.Join(dir, name), smokeWAV(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	tracks, err := (library.MediaCatalog{Directory: dir}).Items(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	path, _, err := openQueueState()
	if err != nil {
		t.Fatal(err)
	}
	setup := model{MusicDirectory: dir, MediaQueuePath: path}
	setup = setup.enqueueMedia(tracks[0]).enqueueMedia(tracks[1])
	launch := func(socket string) *player.Player {
		t.Helper()
		worker := mpv.NewProcess(socket)
		if err := worker.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = worker.Stop() })
		if err := worker.WaitReady(); err != nil {
			t.Fatal(err)
		}
		playback, err := player.New(socket)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = playback.Close() })
		return playback
	}
	_, state, err := openQueueState()
	if err != nil || len(state.Upcoming) != 2 {
		t.Fatalf("restored queue: %+v %v", state, err)
	}
	m := model{Player: launch(filepath.Join(dir, "ipc")), MusicDirectory: dir, MediaQueuePath: path, MediaQueue: state.Upcoming}
	devices, err := m.Player.AudioDevices()
	if err != nil || len(devices) == 0 {
		t.Fatalf("mpv device enumeration: %v, %v", devices, err)
	}
	if err := m.Player.SetAudioDevice("auto"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "first.wav")); err != nil {
		t.Fatal(err)
	}
	m.AudioLeveling = audioLeveling{0, 1, 2}
	m = m.playNextQueuedMedia()
	if m.AppliedAudioLevel != 1 || m.AudioLevelStatus != "" {
		t.Fatalf("could not load gentle audio leveling: %q", m.AudioLevelStatus)
	}
	if len(m.SkippedMedia) != 1 || m.PendingMedia.Ref.ID != "second.wav" {
		t.Fatalf("queue did not continue after missing item: %v", m.PlaybackStatus)
	}
	advance := func(condition func(model) bool) {
		t.Helper()
		until := time.Now().Add(6 * time.Second)
		for time.Now().Before(until) {
			m, _ = m.reconcilePlayback(snapshotPlayback(m.Player), time.Now())
			if condition(m) {
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		t.Fatalf("playback did not reach expected state, status=%q", m.PlaybackStatus)
	}
	advance(func(current model) bool { return current.SourceMedia.Ref.ID == "second.wav" })
	// A second instance edits the queue while this instance is playing.
	_, otherState, err := openQueueState()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "first.wav"), smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	other := model{MusicDirectory: dir, MediaQueuePath: path, MediaQueue: otherState.Upcoming, SkippedMedia: otherState.Skipped}
	other = other.enqueueMedia(tracks[0])
	if len(other.MediaQueue) != 1 {
		t.Fatalf("second instance could not queue a track: %v", other.PlaybackStatus)
	}
	advance(func(current model) bool { return current.SourceMedia.Ref.ID == "first.wav" })

	advance(func(current model) bool { return current.PlayingEntryID == 0 && current.PendingEntryID == 0 })
	_, state, err = openQueueState()
	if err != nil || len(state.Upcoming) != 0 || len(state.Skipped) != 1 {
		t.Fatalf("queue after playback: %+v %v", state, err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/working" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(smokeWAV())
	}))
	defer server.Close()
	m, _ = m.loadStation(radio.Station{ID: "fixture", StreamURL: server.URL + "/missing", BackupURLs: []string{server.URL + "/working"}})
	if m.AppliedAudioLevel != 0 || m.AudioLevelStatus != "" {
		t.Fatalf("could not remove audio leveling for radio: %q", m.AudioLevelStatus)
	}
	m.PendingSince = time.Now().Add(-stationTuneGracePeriod)
	advance(func(current model) bool {
		return current.CurrentStationID == "fixture" && current.StationEndpoint == server.URL+"/working"
	})

	report := m.diagnosticReport()
	if !strings.Contains(report, "startup timeout") || !strings.Contains(report, "backup endpoint") ||
		!strings.Contains(report, "confirmed") || strings.Contains(report, server.URL) {
		t.Fatalf("unexpected playback incident report: %s", report)
	}

	// A queued interlude suspends the actual DJ Set clock and resumes its exact stage.
	intent := radio.VibeIntent(radio.Presets[0])
	compatible := slices.IndexFunc(radio.Stations, intent.Criteria.Matches)
	if compatible < 0 {
		t.Fatal("test vibe has no compatible stations")
	}
	originalStations := radio.Stations
	t.Cleanup(func() { radio.Stations = originalStations })
	fixture := originalStations[compatible]
	fixture.ID, fixture.StreamURL, fixture.BackupURLs = "fixture", server.URL+"/working", nil
	radio.Stations = []radio.Station{fixture}
	m.DJSetProgressPath, _, err = openDJSetProgress()
	if err != nil {
		t.Fatal(err)
	}
	m.ActiveIntent = intent
	m.DJSet = djSet{Intent: intent, Phase: 1, Started: time.Now().Add(-7 * time.Minute)}
	m = m.saveDJSetProgress(time.Now(), true)
	m = m.enqueueMedia(tracks[1]).playNextQueuedMedia()
	suspended := m.RadioInterlude.Set
	if !suspended.valid() || suspended.Phase != 1 || m.DJSet.active() {
		t.Fatalf("DJ Set was not suspended on queue start: %+v", suspended)
	}
	advance(func(current model) bool { return current.RadioInterlude.Ready })
	m = m.resumeRadioInterlude()
	if !m.DJSet.active() || m.DJSet.Phase != suspended.Phase || m.SavedDJSetProgress.Elapsed != suspended.Elapsed {
		t.Fatalf("DJ Set resumed at the wrong position: %+v (wanted %+v)", m.SavedDJSetProgress, suspended)
	}

	// Exercise saving and reopening a bookmark before loading an audiobook at that moment.
	wave := smokeWAV()
	book := append(wave[:44:44], bytes.Repeat(wave[44:], 8)...)
	binary.LittleEndian.PutUint32(book[4:], uint32(len(book)-8))
	binary.LittleEndian.PutUint32(book[40:], uint32(len(book)-44))
	if err := os.WriteFile(filepath.Join(dir, "book.m4b"), book, 0600); err != nil {
		t.Fatal(err)
	}
	items, err := (library.MediaCatalog{Directory: dir}).Items(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(items, func(item source.MediaItem) bool { return item.Kind == source.MediaAudiobook })
	if index < 0 {
		t.Fatal("audiobook missing from library")
	}
	item := items[index]
	m, _ = m.loadSourceMedia(item)
	advance(func(current model) bool { return current.SourceMedia.Ref == item.Ref })
	if err := m.Player.Seek(3*time.Second, true); err != nil {
		t.Fatal(err)
	}
	advance(func(current model) bool { return snapshotPlayback(current.Player).Position >= 3*time.Second })
	m.LastPlayback = snapshotPlayback(m.Player)
	m = m.openMediaBookmarks(item).updateMediaBookmarks(listeningToolKey("a"))
	m.MediaBookmarks.Name = "Chapter excerpt"
	m = m.updateMediaBookmarks(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.MediaBookmarks.Items) != 1 {
		t.Fatalf("bookmark was not saved: %s", m.MediaBookmarks.Status)
	}
	position := m.MediaBookmarks.Items[0].Position
	m = (model{Player: launch(filepath.Join(dir, "reopened")), MusicDirectory: dir}).openMediaBookmarks(item)
	m = m.updateMediaBookmarks(tea.KeyMsg{Type: tea.KeyEnter})
	advance(func(current model) bool {
		return current.SourceMedia.Ref == item.Ref && snapshotPlayback(current.Player).Position >= position-time.Second/4
	})

	// The publisher is offline before a fresh model loads the downloaded episode.
	episode := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{
		Source: source.Source{Kind: source.KindPodcast, URI: server.URL},
		ID:     "offline-fixture", URI: server.URL + "/working", Name: "Offline episode",
	}}
	if err := savePodcastDownload(t.Context(), episode); err != nil {
		t.Fatal(err)
	}
	server.Close()
	m = model{Player: launch(filepath.Join(dir, "offline"))}
	var started bool
	m, started = m.loadSourceMedia(episode)
	if !started {
		t.Fatalf("offline load failed: %s", m.PlaybackStatus)
	}
	advance(func(current model) bool { return current.SourceMedia.Ref == episode.Ref })

}
