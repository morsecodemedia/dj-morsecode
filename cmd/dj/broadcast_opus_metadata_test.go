package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalOggOpusMetadataChainDecodesBothSegments(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg with libopus is needed for the local Opus metadata check")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	dir := t.TempDir()
	encode := func(title string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono", "-t", "0.12",
			"-c:a", "libopus", "-metadata", "title="+title, "-f", "ogg", "pipe:1")
		data, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte("OpusTags")) || !bytes.Contains(data, []byte(title)) {
			t.Fatalf("missing comment header for %q", title)
		}
		return data
	}
	measure := func(file string, data []byte) int {
		t.Helper()
		name := filepath.Join(dir, file)
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		decoded, err := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error",
			"-i", name, "-ac", "1", "-ar", "48000", "-f", "s16le", "pipe:1").Output()
		if err != nil {
			t.Fatal(err)
		}
		return len(decoded)
	}
	first, second := encode("Private fixture one"), encode("Private fixture two")
	want := measure("first.opus", first) + measure("second.opus", second)
	got := measure("chained.opus", bytes.Join([][]byte{first, second}, nil))
	if got != want {
		t.Fatalf("chained stream decoded to %d PCM bytes, independent segments decoded to %d", got, want)
	}
}
