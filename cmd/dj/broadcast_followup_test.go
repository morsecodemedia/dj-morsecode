package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBroadcastTemplateReordersAndMeasuresLocalAudio(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe unavailable")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "quiet.wav"), smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	input, output := filepath.Join(dir, "input.json"), filepath.Join(dir, "template.json")
	r := broadcastRundown{Name: "Fixture", SlotSeconds: 12, Segments: []broadcastSegment{
		{Kind: "audio", Title: "Audio", Seconds: 10, File: "quiet.wav", ApprovedForBroadcast: true},
		{Kind: "live", Title: "Host", Seconds: 2},
	}}
	if err := saveStateJSON(input, r); err != nil {
		t.Fatal(err)
	}
	if err := reviewBroadcastTemplate(t.Context(), []string{input, output, "--measure", "2", "1"}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	saved, err := readOfflineAuditFile[broadcastRundown](output, 64<<10)
	if err != nil || len(saved.Segments) != 2 || saved.Segments[0].Kind != "live" || saved.Segments[1].Seconds >= 10 {
		t.Fatalf("unexpected reviewed template: %+v, %v", saved, err)
	}
}

func TestHybridRundownMutesMicWhenReturningToAutomation(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "quiet.wav"), smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	opening := broadcastSegment{Kind: "audio", Title: "Opening", File: "quiet.wav", Seconds: 2, ApprovedForBroadcast: true}
	p := &liveProgram{mixer: newLiveProgramMixer(), root: dir, ffmpeg: "ffmpeg", segments: []broadcastSegment{
		opening, {Kind: "live", Title: "Mic break", Seconds: 2}, opening,
	}}
	defer p.stopProgramAudio()
	var output bytes.Buffer
	mic := &liveMicControls{}
	now := time.Now()
	p.hybridCommand(t.Context(), mic, "fallback 1", true, now, &output)
	p.hybridCommand(t.Context(), mic, "auto", true, now, &output)
	p.tickHybrid(t.Context(), mic, now.Add(2*time.Second), &output)
	if !mic.muted.Load() || p.clock.index != 2 || p.mixer.bed.Load() == nil {
		t.Fatal("missed live cue had no fallback")
	}
	p.hybridCommand(t.Context(), mic, "host", true, now.Add(2*time.Second), &output)
	if mic.muted.Load() || !p.clock.hosting {
		t.Fatal("host did not take over")
	}
	p.tickHybrid(t.Context(), mic, now.Add(4*time.Second), &output)
	if !mic.muted.Load() || p.clock.hosting || p.clock.index != 3 {
		t.Fatal("prerecorded segment did not take back control")
	}
	p.tickHybrid(t.Context(), mic, now.Add(6*time.Second), &output)
	if !p.clock.started.IsZero() || p.mixer.bed.Load() != nil {
		t.Fatal("rundown did not stop at end")
	}
}

func TestProgramRecordingWritesPrivateWAVAndTimeline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "airing.wav")
	now := time.Now()
	record, err := openBroadcastRecording(path, now)
	if err != nil {
		t.Fatal(err)
	}
	pcm := []byte{0, 0, 0, 0, 255, 127, 0, 128}
	if _, err := record.Write(pcm); err != nil {
		t.Fatal(err)
	}
	if err := record.event("cue", 2, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := record.close(io.Discard); err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile(path)
	if err != nil || len(wav) != 52 || binary.LittleEndian.Uint32(wav[40:44]) != 8 || !bytes.Equal(wav[44:], pcm) {
		t.Fatal("invalid output WAV", err)
	}
	log, err := os.ReadFile(path + ".events.jsonl")
	if err != nil || !strings.Contains(string(log), `"elapsed_ms":1000`) || !strings.Contains(string(log), `"slot":2`) {
		t.Fatal("missing as-aired cue", err)
	}
	if record.silentFrames != 1 || record.clippedSamples != 2 {
		t.Fatal("recording diagnostics missed PCM values")
	}
	if _, err := openBroadcastRecording(path, now); err == nil {
		t.Fatal("existing recording would be overwritten")
	}
}

func TestInteractiveBroadcastRehearsalCreatesPrivateOutput(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "rundown.json")
	if err := saveStateJSON(path, broadcastRundown{Name: "Fixture", SlotSeconds: 1,
		Segments: []broadcastSegment{{Kind: "live", Title: "Host", Seconds: 1}}}); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "rehearsal.wav")
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	in, writer := io.Pipe()
	defer in.Close()
	defer writer.Close()
	go func() { _, _ = io.WriteString(writer, "auto\nhost\n") }()
	var status bytes.Buffer
	if err := rehearseLiveRundown(ctx, []string{output, "--rundown", path}, in, &status); err != nil {
		t.Fatal(err)
	}
	wav, err := os.Stat(output)
	if err != nil || wav.Size() <= 44 || wav.Mode().Perm() != 0600 {
		t.Fatalf("missing private rehearsal audio: %v, %v", wav, err)
	}
	if !strings.Contains(status.String(), "Host is live") || !strings.Contains(status.String(), "clipped samples") {
		t.Fatalf("missing rundown or audio checks: %s", &status)
	}
}

func TestBroadcastTransportRestartsOpusAfterSocketLoss(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	received := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, stream, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
		if _, err := stream.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"); err != nil {
			t.Error(err)
			return
		}
		if err := stream.Flush(); err != nil {
			t.Error(err)
			return
		}
		header := make([]byte, 4)
		if _, err := io.ReadFull(stream, header); err != nil {
			t.Error(err)
			return
		}
		received <- string(header)
		if socket, ok := conn.(*net.TCPConn); ok {
			_ = socket.SetLinger(0)
		}
	}))
	defer server.Close()

	address, err := url.Parse(server.URL + "/fixture.ogg")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	capture := []string{"-loglevel", "error", "-re", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "3", "-f", "s16le", "pipe:1"}
	mic := &liveMicControls{}
	mic.muted.Store(true)
	for range 2 {
		attempt, err := startBroadcastAttempt(ctx, address, broadcastDestination{Username: "source"}, "fixture", ffmpeg, capture, mic, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := <-attempt.accepted; err != nil {
			attempt.stop()
			t.Fatal(err)
		}
		select {
		case <-attempt.result:
			attempt.result = nil
		case <-ctx.Done():
			attempt.stop()
			t.Fatal("source loss did not stop audio delivery")
		}
		attempt.stop()
		if !attempt.writer.failed.Load() {
			t.Fatal("source loss did not mark the transport failed")
		}
		select {
		case header := <-received:
			if header != "OggS" {
				t.Fatalf("unexpected stream format %q", header)
			}
		default:
			t.Fatal("no Opus stream reached the source")
		}
	}
}
