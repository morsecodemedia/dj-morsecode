package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestRecoveryPreviewThenRestore(t *testing.T) {
	setStationImportConfig(t)
	path, err := appConfigPath("media-queue.json")
	if err != nil {
		t.Fatal(err)
	}
	before := queueState{Upcoming: []source.MediaItem{roadmapMedia("first.wav")}}
	after := queueState{Upcoming: []source.MediaItem{roadmapMedia("second.wav")}}
	if err := saveStateJSON(path, before); err != nil {
		t.Fatal(err)
	}
	if err := saveRecovery("before edit"); err != nil {
		t.Fatal(err)
	}
	dir, err := appConfigPath("recovery")
	if err != nil {
		t.Fatal(err)
	}
	names, err := recoveryNames(dir)
	if err != nil || len(names) != 1 {
		t.Fatalf("snapshots: %v, %v", names, err)
	}
	if err := saveStateJSON(path, after); err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	if err := restoreRecovery(names[0], strings.NewReader("no\n"), &preview); err != nil {
		t.Fatal(err)
	}
	current, err := readQueueState(path)
	if err != nil || !sameQueue(current, after) || !strings.Contains(preview.String(), "Restore media-queue.json") {
		t.Fatalf("preview: %s; queue=%+v, %v", preview.String(), current, err)
	}
	if err := restoreRecovery(names[0], strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	current, err = readQueueState(path)
	if err != nil || !sameQueue(current, before) {
		t.Fatalf("restore=%+v, %v", current, err)
	}
	saved, err := recoveryNames(dir)
	if err != nil || len(saved) != 2 {
		t.Fatalf("missing pre-restore recovery: %v %v", saved, err)
	}
}

func TestSetupLibraryPersistsAndEnvironmentWins(t *testing.T) {
	setStationImportConfig(t)
	dir := t.TempDir()
	fakePlayer := filepath.Join(dir, "mpv")
	if err := os.WriteFile(fakePlayer, []byte("#!/bin/sh\nprintf 'mpv test\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("DJ_MORSECODE_MUSIC_DIR", "")
	library := t.TempDir()
	if err := setup(strings.NewReader(library+"\n\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := configuredMusicDirectory(); got != library {
		t.Fatalf("setup library=%q", got)
	}
	override := t.TempDir()
	t.Setenv("DJ_MORSECODE_MUSIC_DIR", override)
	if got := configuredMusicDirectory(); got != override {
		t.Fatalf("environment override=%q", got)
	}
	var out bytes.Buffer
	if err := doctor(&out, true); err != nil {
		t.Fatal(err)
	}
	var report doctorReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || len(report.Checks) < 3 {
		t.Fatalf("doctor output %s: %v", out.String(), err)
	}
}

func TestPodcastDownloadResumesWithStrongETag(t *testing.T) {
	setStationImportConfig(t)
	audio := smokeWAV()
	var resumed atomic.Bool
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("ETag", `"fixture"`)
		if r.Header.Get("Range") == "bytes=1000-" && r.Header.Get("If-Range") == `"fixture"` {
			resumed.Store(true)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 1000-%d/%d", len(audio)-1, len(audio)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(audio[1000:])
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(audio)))
		_, _ = w.Write(audio[:1000])
	}))
	t.Cleanup(host.Close)
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: host.URL}, ID: "resume", URI: host.URL + "/audio"}}
	if err := savePodcastDownload(t.Context(), item); err == nil || !strings.Contains(err.Error(), "resume") {
		t.Fatalf("first download: %v", err)
	}
	if err := savePodcastDownload(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	path, size := localPodcastEpisode(item)
	data, err := os.ReadFile(path)
	if !resumed.Load() || int(size) != len(audio) || err != nil || !bytes.Equal(data, audio) {
		t.Fatalf("resumed=%v, size=%d, err=%v", resumed.Load(), size, err)
	}
}

func TestQueueUndoAndRefresh(t *testing.T) {
	setStationImportConfig(t)
	path, _, err := openQueueState()
	if err != nil {
		t.Fatal(err)
	}
	items := []source.MediaItem{roadmapMedia("first.wav"), roadmapMedia("second.wav")}
	m := model{MediaQueuePath: path}
	if !m.replaceMediaQueue(items) {
		t.Fatal(m.PlaybackStatus)
	}
	m = m.updateMediaQueue("d").updateMediaQueue("u")
	if !slices.Equal(m.MediaQueue, items) {
		t.Fatal(m.PlaybackStatus)
	}
	other := m
	if !other.replaceMediaQueue(items[1:]) {
		t.Fatal(other.PlaybackStatus)
	}
	m = m.refreshSharedPlaybackState(time.Now())
	if !slices.Equal(m.MediaQueue, items[1:]) {
		t.Fatalf("live queue=%+v", m.MediaQueue)
	}
}
