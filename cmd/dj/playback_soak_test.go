package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestLiveMPVPlaybackSoak(t *testing.T) {
	if os.Getenv("DJ_TEST_LIVE_MPV") != "1" {
		t.Skip("set DJ_TEST_LIVE_MPV=1 for synthetic playback")
	}
	setStationImportConfig(t)
	dir, err := os.MkdirTemp("", "dj-soak-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("MPV_HOME", dir)
	for name, data := range map[string][]byte{"mpv.conf": []byte("ao=null\n"), "silence.wav": smokeWAV()} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	tracks, err := (library.MediaCatalog{Directory: dir}).Items(t.Context())
	if err != nil || len(tracks) != 1 {
		t.Fatalf("fixture: %v, %v", tracks, err)
	}
	socket := filepath.Join(dir, "ipc")
	process := mpv.NewProcess(socket)
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Stop() })
	if err := process.WaitReady(); err != nil {
		t.Fatal(err)
	}
	playback, err := player.New(socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = playback.Close() })
	var running atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		running.Add(1)
		defer running.Add(-1)
		if r.URL.Path == "/failed" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(smokeWAV())
	}))
	defer server.Close()
	relay, closeRelay, err := remote.OpenStreamRelay()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeRelay)
	m := model{Player: playback, MusicDirectory: dir, PodcastRelay: relay}
	advance := func(done func(model) bool) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			m, _ = m.reconcilePlayback(snapshotPlayback(playback), time.Now())
			if done(m) {
				return
			}
		}
		t.Fatalf("soak fixture did not reach expected state: %q", m.PlaybackStatus)
	}
	for i := range 4 {
		m, _ = m.loadStation(radio.Station{ID: "soak", StreamURL: server.URL + "/failed", BackupURLs: []string{server.URL + "/working"}})
		m.PendingSince = time.Now().Add(-stationTuneGracePeriod)
		advance(func(v model) bool { return v.CurrentStationID == "soak" && v.StationEndpoint == server.URL+"/working" })
		item := tracks[0]
		if i%2 == 1 {
			item = source.MediaItem{Kind: source.MediaEpisode, Title: "Synthetic episode", Ref: source.ItemRef{ID: "fixture", URI: server.URL + "/working", Source: source.Source{Kind: source.KindPodcast, URI: server.URL}}}
		}
		m = m.enqueueMedia(item).playNextQueuedMedia()
		advance(func(v model) bool { return v.SourceMedia.Valid() })
	}
	if err := playback.Close(); err != nil {
		t.Fatal(err)
	}
	if err := process.Stop(); err != nil {
		t.Fatal(err)
	}
	closeRelay()
	server.CloseClientConnections()
	if running.Load() != 0 {
		t.Fatal("fixture HTTP connections remained active")
	}
	if _, err := os.Lstat(socket); !os.IsNotExist(err) {
		t.Fatalf("mpv socket remains: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected soak workspace files: %v %v", entries, err)
	}
}
