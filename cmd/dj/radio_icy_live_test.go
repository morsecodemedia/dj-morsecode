package main

import (
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

// Authored silence, generated with FFmpeg anullsrc at 8 kHz mono.
//
//go:embed testdata/synthetic-radio.mp3
var radioSilenceMP3 []byte

func TestLiveMPVICYTitleTransitions(t *testing.T) {
	if os.Getenv("DJ_TEST_LIVE_MPV") != "1" {
		t.Skip("set DJ_TEST_LIVE_MPV=1 for synthetic ICY playback")
	}
	setStationImportConfig(t)
	dir, err := os.MkdirTemp("", "dj-icy-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("MPV_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "mpv.conf"), []byte("ao=null\ncache=no\ndemuxer-lavf-probesize=4096\ndemuxer-lavf-analyzeduration=0.05\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ipc := filepath.Join(dir, "ipc")
	proc := mpv.NewProcess(ipc)
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Stop() })
	if err := proc.WaitReady(); err != nil {
		t.Fatal(err)
	}
	client, err := player.New(ipc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	var phase, backupRequests atomic.Int32
	defer phase.Store(10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		interval, byteRate := 1024, 16000
		mp3 := false
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("icy-name", "Synthetic fixture")
		titles := []string{"Alpha", "Beta", "Alpha", "Gamma"}
		first := int32(0)
		if r.URL.Path == "/backup" {
			backupRequests.Add(1)
			titles = []string{"Delta", "Épsilon"}
			interval, byteRate, mp3 = 256, 2000, true
			w.Header().Set("Content-Type", "audio/mpeg")
			first = 4
		}

		w.Header().Set("icy-metaint", fmt.Sprint(interval))
		block := make([]byte, interval)
		copy(block, smokeWAV()[:44])
		binary.LittleEndian.PutUint32(block[4:], 0xffffffff)
		binary.LittleEndian.PutUint32(block[40:], 0xffffffff)
		position := 0
		for index, title := range titles {
			stage := first + int32(index)
			for packet := 0; phase.Load() <= stage; packet++ {
				if stage == 5 && packet == 0 {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(3250 * time.Millisecond):
					}
				}
				if mp3 {
					for i := range block {
						block[i] = radioSilenceMP3[position]
						position = (position + 1) % len(radioSilenceMP3)
					}
				}
				if _, err := w.Write(block); err != nil {
					return
				}
				clear(block)
				tag := []byte("StreamTitle='Fixture - " + title + "';")
				meta := make([]byte, 1+16*((len(tag)+15)/16))
				meta[0] = byte((len(meta) - 1) / 16)
				copy(meta[1:], tag)
				// An empty ICY packet must not remove the current title.
				if packet%3 == 1 {
					meta = []byte{0}
				}
				if _, err := w.Write(meta); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				if stage == 2 && packet == 0 {
					phase.CompareAndSwap(2, 3)
					break
				}
				select {
				case <-r.Context().Done():
					return
				case <-time.After(time.Duration(interval) * time.Second / time.Duration(byteRate)):
				}
			}
		}
	}))
	defer func() { phase.Store(10); server.Close() }()
	station := radio.Station{ID: "synthetic-icy", Name: "Synthetic ICY", StreamURL: server.URL + "/primary", BackupURLs: []string{server.URL + "/backup"}}
	m, ok := (model{Player: client}).loadStation(station)
	if !ok {
		t.Fatal(m.PlaybackStatus)
	}
	var titles []string
	var last playbackSnapshot
	for end := time.Now().Add(38 * time.Second); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		snapshot := snapshotPlayback(client)
		last = snapshot
		next, _ := m.updatePlaybackSample(playbackSampleMsg{Generation: m.PlaybackGeneration, Snapshot: snapshot})
		m = next.(model)
		title := m.PlaybackItem.Title
		if title != "" && (len(titles) == 0 || titles[len(titles)-1] != title) {
			titles = append(titles, title)
		}
		stage := phase.Load()
		switch {
		case stage == 0 && title == "Alpha", stage == 1 && title == "Beta", stage == 3 && title == "Gamma", stage == 4 && title == "Delta", stage == 5 && title == "Épsilon":
			phase.CompareAndSwap(stage, stage+1)
		}

		if title == "Épsilon" {
			break
		}
	}
	want := []string{"Alpha", "Beta", "Gamma", "Delta", "Épsilon"}
	if !slices.Equal(titles, want) || m.StationEndpoint != station.BackupURLs[0] || !m.RadioLyricsClock.anchored {
		t.Fatalf("transitions %v (want %v), status=%q, anchor=%t; phase=%d requests=%d pending=%d last=%+v", titles, want, m.PlaybackStatus, m.RadioLyricsClock.anchored, phase.Load(), backupRequests.Load(), m.PendingEntryID, last)
	}
}

func TestLiveMPVPassageCheckpointsWithinRange(t *testing.T) {
	if os.Getenv("DJ_TEST_LIVE_MPV") != "1" {
		t.Skip("set DJ_TEST_LIVE_MPV=1 for synthetic passage playback")
	}
	dir, err := os.MkdirTemp("", "dj-passage-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("MPV_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "mpv.conf"), []byte("ao=null\n"), 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "passage.wav")
	if err := os.WriteFile(file, smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "ipc")
	proc := mpv.NewProcess(socket)
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Stop() })
	if err := proc.WaitReady(); err != nil {
		t.Fatal(err)
	}
	client, err := player.New(socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var latest time.Duration
	start, end := 200*time.Millisecond, 750*time.Millisecond
	if err := playCheckpointedPassage(ctx, client, file, start, end, func(at time.Duration) error { latest = at; return nil }); err != nil {
		t.Fatal(err)
	}
	if latest <= start || latest >= end {
		t.Fatalf("checkpoint %s outside excerpt range", latest)
	}
}
