package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os/exec"
	"testing"
	"time"
)

func TestLiveMicDefaultsToMutedAndClampsGain(t *testing.T) {
	mic := &liveMicControls{}
	mic.gain.Store(100)
	mic.muted.Store(true)
	var output bytes.Buffer
	loud := []byte{0xff, 0x7f, 0x00, 0x80}
	if err := pumpLivePCM(bytes.NewReader(loud), &output, mic, nil); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if !bytes.Equal(output.Bytes(), []byte{0, 0, 0, 0}) {
		t.Fatal("muted microphone emitted samples")
	}
	applyLiveMicCommand(mic, "unmute", false, time.Second, io.Discard)
	if !mic.muted.Load() {
		t.Fatal("unmuted before source confirmation")
	}
	applyLiveMicCommand(mic, "unmute", true, time.Second, io.Discard)
	applyLiveMicCommand(mic, "gain 200", true, time.Second, io.Discard)
	applyLiveMicCommand(mic, "gain 250", true, time.Second, io.Discard)
	output.Reset()
	quiet := make([]byte, 4)
	binary.LittleEndian.PutUint16(quiet, 1000)
	binary.LittleEndian.PutUint16(quiet[2:], 0x8000)
	if err := pumpLivePCM(bytes.NewReader(quiet), &output, mic, nil); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(output.Bytes()) != 2000 || binary.LittleEndian.Uint16(output.Bytes()[2:]) != 0x8000 {
		t.Fatalf("unexpected amplified PCM %v", output.Bytes())
	}
}

func TestLiveMicPipelineEncodesSyntheticPCM(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	mic := &liveMicControls{}
	mic.gain.Store(100)
	var output bytes.Buffer
	err = streamLiveMic(ctx, ffmpeg, []string{
		"-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo",
		"-t", "0.3", "-f", "s16le", "pipe:1",
	}, mic, nil, &output, nil)
	if err == nil || !bytes.HasPrefix(output.Bytes(), []byte("OggS")) ||
		!bytes.Contains(output.Bytes(), []byte("OpusHead")) {
		t.Fatalf("expected a completed synthetic mic stream, got %d bytes, %v", output.Len(), err)
	}
}
