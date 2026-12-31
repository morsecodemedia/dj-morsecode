package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestASCIILocalCollectionListsSupportedFilesInOrder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"02.WEBM", "readme.txt", "01.gif"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "03.mp4"), 0700); err != nil {
		t.Fatal(err)
	}
	paths, err := localAnimationPaths(dir)
	want := []string{filepath.Join(dir, "01.gif"), filepath.Join(dir, "02.WEBM")}
	if err != nil || !slices.Equal(paths, want) {
		t.Fatalf("collection: %v, %v", paths, err)
	}
}

func TestASCIICollectionCyclesAndSynchronizesToDistinctSongs(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	dir := t.TempDir()
	first, second := filepath.Join(dir, "01.mkv"), filepath.Join(dir, "02.mkv")
	if data, err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=red:size=48x24:rate=18",
		"-frames:v", "2", "-c:v", "ffv1", first).CombinedOutput(); err != nil {
		t.Fatalf("generate animation: %v %s", err, data)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	p := &asciiPlaylist{ctx: ctx, paths: []string{first, second}, loop: true}
	m := (asciiVideoModel{playlist: p}).selectAnimation(0)
	defer p.stop()
	finish := func(m asciiVideoModel) asciiVideoModel {
		t.Helper()
		for frame := range m.frames {
			if frame.err != nil {
				t.Fatal(frame.err)
			}
			m.received = true
		}
		if !m.received {
			t.Fatal("expected frames before EOF")
		}
		return m.finishAnimation(nil)
	}
	m = finish(m)
	if p.index != 1 || m.ended {
		t.Fatal("did not advance after EOF")
	}
	m = finish(m)
	if p.index != 0 || m.ended {
		t.Fatal("did not loop the collection")
	}
	p.onSongChange = true
	m = finish(m)
	if p.index != 0 {
		t.Fatal("song sync advanced at EOF")
	}
	m = m.followSong("first").followSong("first").followSong("")
	if p.index != 0 {
		t.Fatal("same song or missing metadata advanced the animation")
	}
	m = m.followSong("second")
	if p.index != 1 {
		t.Fatal("new song did not advance the animation")
	}
	p.loop, p.onSongChange = false, false
	m = finish(m)
	if !m.ended || p.index != 1 {
		t.Fatal("collection should stop at its last clip without looping")
	}
}

func TestASCIIVisualizerIgnoresRadioAlbumRefreshAndSpokenMedia(t *testing.T) {
	m := model{CurrentStationID: "station"}
	first := m.animationSongKey(true, "entry1", "The Artist", "A Song")
	if first == "" || first != m.animationSongKey(true, "entry2\x00Album correction", "the   artist", "A Song") {
		t.Fatal("same song received a different visualizer identity")
	}
	if first == m.animationSongKey(true, "entry2", "The Artist", "Another Song") {
		t.Fatal("distinct song received the same visualizer identity")
	}
	m.SourceMedia.Kind = source.MediaEpisode
	if got := m.animationSongKey(false, "episode", "Host", "Title"); got != "" {
		t.Fatalf("spoken episode produced a song identity: %q", got)
	}
}
