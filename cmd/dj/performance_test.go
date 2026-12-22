package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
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
