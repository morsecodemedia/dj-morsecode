package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestScheduledOfflineJobBacksOffAndResumes(t *testing.T) {
	setStationImportConfig(t)
	var requests atomic.Int32
	publisher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "fixture temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = io.WriteString(w, "local synthetic fixture")
	}))
	defer publisher.Close()
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Fixture episode", PublishedAt: time.Now(),
		Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: publisher.URL}, ID: "episode", URI: publisher.URL + "/audio", Name: "Fixture episode"}}
	cache, _, err := openEpisodeCache()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(cache, map[string]podcast.Feed{publisher.URL: {URL: publisher.URL, Episodes: []source.MediaItem{item}}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	due := now.Add(time.Minute)
	if err := scheduleOfflineEpisode(publisher.URL, item.Ref.ID, due.Format(time.RFC3339), io.Discard); err != nil {
		t.Fatal(err)
	}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSuffix(filepath.Base(path), ".audio")
	if attempted, err := runOfflineJob(t.Context(), id, true, func() time.Time { return now }); attempted || err != nil {
		t.Fatalf("early run=%t, %v", attempted, err)
	}
	if attempted, err := runOfflineJob(t.Context(), id, true, func() time.Time { return due }); !attempted || err == nil {
		t.Fatalf("failed run=%t, %v", attempted, err)
	}
	entries, err := readOfflineJobs()
	if err != nil || len(entries) != 1 || entries[0].Job.Attempts != 1 || !entries[0].Job.RunAfter.Equal(due.Add(5*time.Minute)) {
		t.Fatalf("retry=%+v, %v", entries, err)
	}
	if attempted, err := runOfflineJob(t.Context(), id, true, func() time.Time { return due.Add(5 * time.Minute) }); !attempted || err != nil {
		t.Fatalf("retry run=%t, %v", attempted, err)
	}
	if path, size := localPodcastEpisode(item); path == "" || size == 0 {
		t.Fatal("missing completed download")
	}
	if entries, err := readOfflineJobs(); err != nil || len(entries) != 0 {
		t.Fatalf("completed job still scheduled: %v, %v", entries, err)
	}
}
