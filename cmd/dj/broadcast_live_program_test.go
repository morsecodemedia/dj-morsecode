package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestLiveMusicAttacksHoldsAndReleasesUnderSpeech(t *testing.T) {
	mixer := newLiveProgramMixer()
	mixer.musicPercent.Store(100)
	bed := &liveBed{frames: make(chan []byte, 1), cancel: func() {}}
	mixer.replaceBed(bed)
	bedFrame := constantLivePCM(4000)
	var mixed []byte
	mix := func(mic int16) int16 {
		mixed = constantLivePCM(mic)
		bed.frames <- bedFrame
		mixer.mix(mixed, int64(mic))
		return int16(binary.LittleEndian.Uint16(mixed[len(mixed)-2:]))
	}
	if output := mix(0); output != 4000 {
		t.Fatalf("unexpected unducked output %d", output)
	}
	for range 3 {
		mix(1200)
	}
	if output := mix(1200); output != 2200 {
		t.Fatalf("expected mic 1200 plus ducked music 1000, got %d", output)
	}
	for range liveDuckHoldBlocks - 1 {
		if output := mix(0); output != 1000 {
			t.Fatalf("music rose during the speech hold: %d", output)
		}
	}
	if output := mix(0); output <= 1000 || output >= 4000 {
		t.Fatalf("release was not a ramp: %d", output)
	}
	for range 25 {
		mix(0)
	}
	if output := mix(0); output != 4000 {
		t.Fatalf("expected full bed level after release, got %d", output)
	}
	mixer.duckPercent.Store(100)
	for range 4 {
		mix(30000)
	}
	if output := mix(30000); output != 32767 {
		t.Fatalf("music mix did not saturate safely: %d", output)
	}
}

func TestPrivateCueStaysOutOfTheProgramUntilTaken(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dir := t.TempDir()
	pcm := filepath.Join(dir, "private-cue.pcm")
	monitor := filepath.Join(dir, "monitor")
	t.Setenv("DJ_TEST_PRIVATE_MONITOR_OUTPUT", pcm)
	if err := os.WriteFile(monitor, []byte("#!/bin/sh\ncat > \"$DJ_TEST_PRIVATE_MONITOR_OUTPUT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	wav := smokeWAV()
	for i := 44; i+1 < len(wav); i += 2 {
		binary.LittleEndian.PutUint16(wav[i:], 4000)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture.wav"), wav, 0600); err != nil {
		t.Fatal(err)
	}
	p := &liveProgram{mixer: newLiveProgramMixer(), ffmpeg: ffmpeg, root: dir, mpv: monitor, cueDevice: "headphones",
		segments: []broadcastSegment{{Kind: "audio", File: "fixture.wav", Title: "Fixture", Seconds: 1, ApprovedForBroadcast: true}}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	defer p.mixer.replaceBed(nil)
	if _, err := p.cue(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := <-p.cueDone; err != nil {
		t.Fatal(err)
	}
	p.stopCue, p.cueDone = nil, nil
	cueAudio, err := os.ReadFile(pcm)
	if err != nil || len(cueAudio) == 0 || bytes.Equal(cueAudio, make([]byte, len(cueAudio))) {
		t.Fatalf("expected private audio, got %d bytes, %v", len(cueAudio), err)
	}
	silent := constantLivePCM(0)
	p.mixer.mix(silent, 0)
	if p.mixer.bed.Load() != nil || !bytes.Equal(silent, constantLivePCM(0)) {
		t.Fatal("private cue leaked into the program")
	}
	if !p.command(ctx, "take", true, io.Discard) || p.mixer.bed.Load() == nil {
		t.Fatal("take did not queue the cued segment for broadcast")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		p.mixer.mix(silent, 0)
		if !bytes.Equal(silent, constantLivePCM(0)) {
			return
		}
		if ctx.Err() != nil {
			t.Fatal("approved cue audio did not reach the program")
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("approved cue audio did not reach the program")
}

func constantLivePCM(level int16) []byte {
	pcm := make([]byte, livePCMBlockBytes)
	for i := 0; i < len(pcm); i += 2 {
		binary.LittleEndian.PutUint16(pcm[i:], uint16(level))
	}
	return pcm
}
