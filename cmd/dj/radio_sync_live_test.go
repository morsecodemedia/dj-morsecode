package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
)

func TestLiveMPVRadioLyricSync(t *testing.T) {
	if os.Getenv("DJ_TEST_LIVE_MPV") != "1" {
		t.Skip("set DJ_TEST_LIVE_MPV=1 to test with real mpv and synthetic silence")
	}
	setStationImportConfig(t)
	dir := t.TempDir()
	t.Setenv("MPV_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "mpv.conf"), []byte("ao=null\n"), 0600); err != nil {
		t.Fatal(err)
	}
	wav := smokeWAV()
	audio := append(wav[:44:44], bytes.Repeat(wav[44:], 20)...)
	binary.LittleEndian.PutUint32(audio[4:], uint32(len(audio)-8))
	binary.LittleEndian.PutUint32(audio[40:], uint32(len(audio)-44))
	path := filepath.Join(dir, "silence.wav")
	if err := os.WriteFile(path, audio, 0600); err != nil {
		t.Fatal(err)
	}
	// A short socket path avoids macOS sockaddr length limits for nested tests.
	socketDir, err := os.MkdirTemp("", "dj-radio-sync-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	socket := filepath.Join(socketDir, "ipc")
	process := mpv.NewProcess(socket)
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Stop() })
	if err := process.WaitReady(); err != nil {
		t.Fatal(err)
	}
	client, err := player.New(socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if _, err := client.Load(path); err != nil {
		t.Fatal(err)
	}
	waitSample := func(matches func(playbackSnapshot) bool) playbackSnapshot {
		t.Helper()
		for stop := time.Now().Add(4 * time.Second); time.Now().Before(stop); time.Sleep(30 * time.Millisecond) {
			if got := snapshotPlayback(client); got.Valid && matches(got) {
				return got
			}
		}
		t.Fatal("mpv did not produce the expected sample")
		return playbackSnapshot{}
	}
	first := waitSample(func(s playbackSnapshot) bool { return s.RootID != 0 && s.Position >= 100*time.Millisecond && !s.IsIdle })
	started := time.Now()
	a := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture artist", Title: "First track"}
	b := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture artist", Title: "Second track"}
	m := model{CurrentStationID: "fixture", LastTrack: "first", PlaybackItem: a}
	m = m.updateRadioLyricClock(first, playbackTrack{TrackID: "first", Observed: true}, metadata.PlaybackItem{}, started)
	if m.RadioLyricsClock.anchored {
		t.Fatal("mid-track tune received a track-start anchor")
	}
	boundary := waitSample(func(s playbackSnapshot) bool { return s.Position >= first.Position+100*time.Millisecond })
	m.PlaybackItem, m.LastTrack = b, "second"
	m = m.updateRadioLyricClock(boundary, playbackTrack{TrackID: "second", Observed: true}, a, time.Now())
	if !m.RadioLyricsClock.anchored {
		t.Fatal("observed metadata boundary did not establish a clock")
	}
	advanced := waitSample(func(s playbackSnapshot) bool { return s.Position >= boundary.Position+400*time.Millisecond })
	m.RadioLyricsClock.samplePlayback(advanced, time.Now())
	expected := advanced.Position - boundary.Position
	if drift := (m.playbackPosition() - expected).Abs(); drift > 20*time.Millisecond {
		t.Fatalf("sync error %v, expected position %v, got %v", drift, expected, m.playbackPosition())
	}
	m.RadioLyricsClock.samplePlayback(advanced, time.Now().Add(100*time.Millisecond))
	if m.playbackPosition() != expected {
		t.Fatal("buffered sample advanced the clock")
	}
	if err := client.SetPaused(true); err != nil {
		t.Fatal(err)
	}
	paused := waitSample(func(s playbackSnapshot) bool { return s.Paused })
	m.RadioLyricsClock.samplePlayback(paused, time.Now().Add(150*time.Millisecond))
	if m.playbackPosition() != expected {
		t.Fatal("pause advanced the clock")
	}
	if err := client.Seek(8*time.Second, true); err != nil {
		t.Fatal(err)
	}
	if err := client.SetPaused(false); err != nil {
		t.Fatal(err)
	}
	seeked := waitSample(func(s playbackSnapshot) bool { return !s.Paused && !s.IsIdle && s.Position >= 8*time.Second })
	m.RadioLyricsClock.samplePlayback(seeked, time.Now().Add(200*time.Millisecond))
	if m.RadioLyricsClock.anchored {
		t.Fatalf("discontinuous seek kept an unsafe sync anchor: before pause %s, paused %s, resumed %s", advanced.Position, paused.Position, seeked.Position)
	}
	if _, err := client.Load(path); err != nil {
		t.Fatal(err)
	}
	fresh := waitSample(func(s playbackSnapshot) bool { return s.RootID != 0 && s.RootID != seeked.RootID && !s.IsIdle })
	m = m.updateRadioLyricClock(fresh, playbackTrack{TrackID: "second", Observed: true}, b, time.Now())
	if m.RadioLyricsClock.anchored {
		t.Fatal("new stream inherited prior anchor")
	}
}
