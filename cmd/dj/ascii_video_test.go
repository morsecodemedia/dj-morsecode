package main

import (
	"bufio"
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
	frame := make(asciiFrame, asciiFrameBytes)
	for i := range frame {
		if (i/3)%asciiFrameWidth >= asciiFrameWidth/2 {
			frame[i] = 255
		}
	}
	rows := strings.Split(renderTerminalFrame(frame, asciiFrameWidth, asciiFrameHeight, 40, 8, asciiMono, false), "\n")
	if len(rows) != 8 {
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
		"-i", "testsrc=size=72x128:rate=18", "-t", "0.22", "-c:v", "ffv1", path).CombinedOutput()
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
		if frame.err != nil || len(frame.pixels) != frame.width*frame.height*3 || frame.height != asciiDecodeLimit || frame.width >= frame.height {
			t.Fatalf("unexpected decoder result: %v, %d pixels", frame.err, len(frame.pixels))
		}
		count++
	}
	if count != 4 {
		t.Fatalf("got %d frames, want 4", count)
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

func TestASCIIContourGlyphsPreserveStrongEdges(t *testing.T) {
	for _, tc := range []struct {
		samples [4]int
		glyph   byte
	}{
		{[4]int{20, 150, 20, 150}, '|'},
		{[4]int{20, 20, 150, 150}, '-'},
		{[4]int{20, 80, 80, 180}, '/'},
		{[4]int{80, 180, 20, 80}, '\\'},
	} {
		if got := asciiGlyph(tc.samples); got != tc.glyph {
			t.Errorf("samples %v mapped to %q, want %q", tc.samples, got, tc.glyph)
		}
	}
}

func TestASCIIColorIsOptionalAndResetsAfterEachRow(t *testing.T) {
	frame := make(asciiFrame, asciiFrameBytes)
	for i := 0; i < len(frame); i += 3 {
		frame[i], frame[i+1], frame[i+2] = 224, 120, 40
	}
	mono := renderTerminalFrame(frame, asciiFrameWidth, asciiFrameHeight, 100, 24, asciiMono, false)
	if strings.Contains(mono, "\x1b") {
		t.Fatal("monochrome emitted color escapes")
	}
	for _, tc := range []struct {
		mode asciiColorMode
		code string
	}{
		{asciiIndexed, "\x1b[38;5;"},
		{asciiTrueColor, "\x1b[38;2;"},
	} {
		color := renderTerminalFrame(frame, asciiFrameWidth, asciiFrameHeight, 100, 24, tc.mode, false)
		for _, row := range strings.Split(color, "\n") {
			if !strings.HasPrefix(row, tc.code) || !strings.HasSuffix(row, "\x1b[39m") || strings.Count(row, tc.code) != 1 {
				t.Fatalf("color was not emitted as a bounded run: %q", row)
			}
		}
	}
}

func TestASCIIDemoDetailAtMultipleSizes(t *testing.T) {
	frame := asciiDemoFrame(73)
	if !bytes.Equal(frame, asciiDemoFrame(73)) {
		t.Fatal("same demo frame is unstable")
	}
	for _, size := range [][2]int{{80, 24}, {160, 48}, {240, 72}} {
		rendered := renderTerminalFrame(frame, asciiFrameWidth, asciiFrameHeight, size[0], size[1], asciiMono, false)
		rows := strings.Split(rendered, "\n")
		glyphs := map[byte]bool{}
		for _, row := range rows {
			if len(row) > size[0] {
				t.Fatalf("row overflow at %v", size)
			}
			for i := range len(row) {
				glyphs[row[i]] = true
			}
		}
		if len(rows) > size[1] || len(glyphs) < 8 {
			t.Fatalf("unexpected scene detail at %v: %d lines, %d glyphs", size, len(rows), len(glyphs))
		}
	}
}

func TestASCIIBlocksKeepTwoColorsAcrossFourQuadrants(t *testing.T) {
	teal := asciiRGB{20, 200, 185}
	amber := asciiRGB{245, 115, 20}
	for _, tc := range []struct {
		samples [4]asciiRGB
		glyph   rune
	}{
		{[4]asciiRGB{teal, teal, amber, amber}, '▀'},
		{[4]asciiRGB{teal, amber, teal, amber}, '▌'},
		{[4]asciiRGB{amber, teal, teal, amber}, '▞'},
	} {
		glyph, foreground, background := asciiBlockCell(tc.samples)
		if glyph != tc.glyph || foreground != teal || background != amber {
			t.Fatalf("quadrants lost the original colors: %q, %+v, %+v", glyph, foreground, background)
		}
	}
	pixels := asciiFrame{20, 200, 185, 20, 200, 185, 245, 115, 20, 245, 115, 20}
	row := renderTerminalFrame(pixels, 2, 2, 10, 10, asciiTrueColor, true)
	if !strings.Contains(row, "\x1b[38;2;") || !strings.Contains(row, "\x1b[48;2;") ||
		!strings.ContainsRune(row, '▀') || !strings.HasSuffix(row, "\x1b[39;49m") {
		t.Fatalf("missing block or color boundary: %q", row)
	}
}

func TestASCIIBlockControlsKeepMonochromeFallback(t *testing.T) {
	m := asciiVideoModel{blocks: true, colorMode: asciiTrueColor, colorSupport: asciiTrueColor}
	toggled, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	m = toggled.(asciiVideoModel)
	if m.blocks || m.colorMode != asciiTrueColor {
		t.Fatal("glyph switch should preserve color")
	}
	mono, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if mono.(asciiVideoModel).colorMode != asciiMono {
		t.Fatal("could not enable monochrome")
	}
}

func TestASCIIImageParserRejectsOversizedAndTruncatedFrames(t *testing.T) {
	for _, input := range []string{"P6\n900 2\n255\n", "P6\n4 3\n255\n123"} {
		if _, err := readASCIIImage(bufio.NewReader(strings.NewReader(input))); err == nil {
			t.Fatalf("invalid frame accepted: %q", input)
		}
	}
}

func TestASCIIToneMapUsesMeasuredGlyphVariety(t *testing.T) {
	seen := map[byte]bool{}
	for _, glyph := range asciiToneGlyphs {
		seen[glyph] = true
	}
	if len(seen) < 60 || asciiToneGlyphs[0] != ' ' || asciiToneGlyphs[255] != '@' {
		t.Fatalf("unexpected calibrated tone map: %d glyphs, ends %q and %q", len(seen), asciiToneGlyphs[0], asciiToneGlyphs[255])
	}
}
