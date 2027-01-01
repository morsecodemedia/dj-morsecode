package main

import (
	"encoding/json"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/lrclib"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
)

func BenchmarkPlaybackSnapshot(b *testing.B) {
	dir, err := os.MkdirTemp("", "dj-bench-")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "ipc")
	listener, err := net.Listen("unix", path)
	if err != nil {
		b.Fatal(err)
	}
	defer listener.Close()
	var requests atomic.Int64
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		decoder, encoder := json.NewDecoder(conn), json.NewEncoder(conn)
		for {
			var request struct {
				Command []string
				ID      int64 `json:"request_id"`
			}
			if decoder.Decode(&request) != nil {
				return
			}
			requests.Add(1)
			var result any
			switch request.Command[1] {
			case "playlist":
				result = []map[string]any{{"id": 1, "playing": true}}
			case "core-idle", "pause", "mute":
				result = false
			case "volume", "time-pos", "duration", "playback-time":
				result = 60
			case "metadata":
				result = map[string]string{"artist": "Artist", "title": "Track"}
			default:
				result = "fixture"
			}
			if encoder.Encode(map[string]any{"request_id": request.ID, "error": "success", "data": result}) != nil {
				return
			}
		}
	}()
	playback, err := player.New(path)
	if err != nil {
		b.Fatal(err)
	}
	defer playback.Close()
	b.ResetTimer()
	for range b.N {
		sample := snapshotPlayback(playback)
		if !sample.Valid || !sample.Audible {
			b.Fatal("invalid fixture")
		}
	}
	b.ReportMetric(float64(requests.Load())/float64(b.N), "ipc/op")
}

func BenchmarkHistoryProjection100K(b *testing.B) {
	listens := make([]observation.RadioTrackListen, 100000)
	for i := range listens {
		listens[i] = observation.RadioTrackListen{Artist: "Artist", Title: fmt.Sprint(i), StationID: "fixture", PlayedAt: time.Unix(int64(i), 0)}
	}
	b.ResetTimer()
	for range b.N {
		_ = history.Derive(nil, nil, listens)
	}
}

func BenchmarkHomeKey(b *testing.B) {
	m := model{}
	key := tea.KeyMsg{Type: tea.KeyDown}
	for range b.N {
		_, _ = m.updateKey(key)
	}
}

func BenchmarkEnrichmentSession(b *testing.B) {
	titles := make([]string, 4096)
	for i := range titles {
		titles[i] = fmt.Sprintf("Synthetic track %d", i)
	}
	match := metadata.EnrichmentMatch{Provider: "fixture", Track: metadata.CanonicalTrack{Artist: "Fixture artist"}}
	b.ReportAllocs()
	for b.Loop() {
		store := metadata.NewEnrichmentStore()
		for _, title := range titles {
			store.Put("Fixture artist", title, match)
			if _, ok := store.Get("Fixture artist", title); !ok {
				b.Fatal("enrichment cache missed the current track")
			}
		}
	}
}

type lyricBenchmarkTransport struct{}

func (lyricBenchmarkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	const payload = `[{"id":42,"trackName":"Fixture song","artistName":"Fixture artist","albumName":"Fixture album","duration":180,"plainLyrics":"An authored synthetic fixture","syncedLyrics":"[00:01.00]An authored synthetic fixture\n[00:03.00]Second fixture line"}]`
	return &http.Response{StatusCode: http.StatusOK, Request: req, Body: io.NopCloser(strings.NewReader(payload))}, nil
}

func BenchmarkRadioLyricLookup(b *testing.B) {
	client := lrclib.Client{BaseURL: "https://fixture.test", HTTPClient: &http.Client{Transport: lyricBenchmarkTransport{}}}
	b.ReportAllocs()
	for b.Loop() {
		match, err := client.FindRadioLyrics(b.Context(), "Fixture artist", "Fixture song", "Fixture album", 180*time.Second)
		if err != nil || match.RecordID != 42 || !match.Timed {
			b.Fatalf("unexpected fixture match: %+v, %v", match, err)
		}
	}
}
