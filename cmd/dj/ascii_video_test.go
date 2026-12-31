package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestASCIIFrameFitsViewportAndMapsGrayLevels(t *testing.T) {
	frame := make(asciiFrame, asciiFrameWidth*asciiFrameHeight)
	for i := range frame {
		if i%asciiFrameWidth >= asciiFrameWidth/2 {
			frame[i] = 255
		}
	}
	rows := strings.Split(renderASCIIFrame(frame, 40, 8), "\n")
	if len(rows) != 7 {
		t.Fatalf("unexpected height %d", len(rows))
	}
	for _, row := range rows {
		if len(row) > 40 || !strings.HasPrefix(row, " ") || !strings.HasSuffix(row, "@") {
			t.Fatalf("unexpected ASCII row %q", row)
		}
	}
}

func TestASCIIVideoPauseResizeAndQuit(t *testing.T) {
	model := asciiVideoModel{frame: asciiDemoFrame(0)}
	resized, _ := model.Update(tea.WindowSizeMsg{Width: 30, Height: 7})
	paused, _ := resized.Update(tea.KeyMsg{Type: tea.KeySpace})
	ticked, _ := paused.Update(asciiVideoTick{})
	m := ticked.(asciiVideoModel)
	if m.demoFrame != 0 || !m.paused || !strings.Contains(m.View(), "resume") {
		t.Fatalf("unexpected paused model: %+v", m)
	}
	playing, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	ticked, _ = playing.Update(asciiVideoTick{})
	if m2 := ticked.(asciiVideoModel); bytes.Equal(m.frame, m2.frame) || m2.demoFrame != 1 {
		t.Fatal("resume did not advance the synthetic frame")
	}
	_, quit := ticked.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if _, ok := quit().(tea.QuitMsg); !ok {
		t.Fatal("escape did not quit")
	}
}

func TestASCIIVideoDecoderReadsSyntheticLocalFile(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "fixture.mkv")
	output, err := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-f", "lavfi",
		"-i", "testsrc=size=128x72:rate=12", "-t", "0.25", "-c:v", "ffv1", path).CombinedOutput()
	if err != nil {
		t.Fatalf("make video fixture: %v %s", err, output)
	}
	frames, done, err := startASCIIVideoDecoder(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); <-done }()
	count := 0
	for frame := range frames {
		if frame.err != nil || len(frame.pixels) != asciiFrameWidth*asciiFrameHeight {
			t.Fatalf("unexpected decoder result: %v, %d pixels", frame.err, len(frame.pixels))
		}
		count++
	}
	if count != 3 {
		t.Fatalf("got %d frames, want 3", count)
	}
	// With the two-frame queue left unread, stopping must still reap FFmpeg.
	stopping, stop := context.WithCancel(ctx)
	_, stopped, err := startASCIIVideoDecoder(stopping, path)
	if err != nil {
		stop()
		t.Fatal(err)
	}
	stop()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("canceled decoder did not exit")
	}

}
