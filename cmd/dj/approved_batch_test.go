package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestOfflineEpisodeUsesOriginalIdentityAfterReopen(t *testing.T) {
	configHome := t.TempDir()
	if runtime.GOOS == "darwin" {
		t.Setenv("HOME", configHome)
	} else {
		t.Setenv("XDG_CONFIG_HOME", configHome)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("audio test data"))
	}))
	defer server.Close()
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: server.URL}, ID: "episode", URI: server.URL + "/audio.mp3", Name: "An episode"}}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := rememberOfflineJob(path, item); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSuffix(filepath.Base(path), ".audio")
	var jobs bytes.Buffer
	if err := listOfflineJobs(&jobs); err != nil || !strings.Contains(jobs.String(), id) {
		t.Fatalf("persisted download job: %q %v", jobs.String(), err)
	}
	if err := resumeOfflineJob(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	jobs.Reset()
	if err := listOfflineJobs(&jobs); err != nil || jobs.Len() != 0 {
		t.Fatalf("completed job still listed: %q %v", jobs.String(), err)
	}
	server.Close()
	items, err := downloadedEpisodes()
	if err != nil || len(items) != 1 || progressKey(items[0]) != progressKey(item) {
		t.Fatalf("offline shelf after reopen: %v, %v", items, err)
	}
	m := model{}
	address, err := m.mediaPlaybackAddress(items[0])
	if err != nil || !filepath.IsAbs(address) {
		t.Fatalf("offline episode selected %q: %v", address, err)
	}
	var verification bytes.Buffer
	if err := verifyOfflineDownloads(&verification); err != nil || !strings.Contains(verification.String(), "verified") {
		t.Fatalf("offline integrity after reopen: %q, %v", verification.String(), err)
	}
	if err := os.WriteFile(address, []byte("bad fixture bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyOfflineDownloads(&verification); err == nil || !strings.Contains(verification.String(), "checksum or size mismatch") {
		t.Fatalf("offline corruption went undetected: %q, %v", verification.String(), err)
	}
	if next := (model{Podcasts: podcastView{RemoveDownload: item}}).removeEpisodeDownload(); next.Podcasts.Status != "Download removed." {
		t.Fatal(next.Podcasts.Status)
	}
	if _, size := localPodcastEpisode(item); size != 0 {
		t.Fatal("audio remains after removing offline copy")
	}
}

func TestSleepTimerFinishesEpisodeWithoutConsumingQueue(t *testing.T) {
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast}, ID: "episode", Name: "An episode"}}
	m := model{PlayingEntryID: 42, SourceMedia: item, MediaQueue: []source.MediaItem{item}, SleepTimer: sleepTimer{RootID: 42}}
	snapshot := playbackSnapshot{IsIdle: true}
	snapshot.MediaEnd.RootID = 42
	snapshot.MediaEnd.Reason = "eof"
	snapshot.MediaEnd.Played = true
	next, ended := m.reconcileMediaEnd(snapshot)
	if !ended || next.SleepTimer.RootID != 0 || len(next.MediaQueue) != 1 || next.episodeState(item) != episodeFinished || !strings.Contains(next.PlaybackStatus, "Sleep timer") {
		t.Fatalf("end-of-episode did not preserve the queue: %d %q", len(next.MediaQueue), next.PlaybackStatus)
	}
}

func TestCommandPaletteRunsFilteredCommand(t *testing.T) {
	start := model{Width: 80}
	next, _ := start.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	state := next.(model)
	if !state.Palette.Open {
		t.Fatal("Ctrl+K left palette closed")
	}
	next, _ = state.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sleep")})
	state = next.(model)
	if items := state.Palette.results(); len(items) != 1 || items[0].Label != "Sleep timer" {
		t.Fatalf("unexpected results %v", items)
	}
	next, _ = state.Update(tea.KeyMsg{Type: tea.KeyEnter})
	state = next.(model)
	if !state.SleepTimer.Open || state.Palette.Open {
		t.Fatal("selecting sleep timer did not open its view")
	}
	state = state.updateSleepTimer("enter", time.Now())
	if state.SleepTimer.Deadline.IsZero() {
		t.Fatal("selecting a duration did not arm the timer")
	}
}
