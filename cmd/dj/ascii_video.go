package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	asciiFrameWidth  = 160
	asciiFrameHeight = 96
	asciiFrameRate   = 12
)

type asciiFrame []byte

type asciiVideoFrameMsg struct {
	pixels asciiFrame
	err    error
}

type asciiVideoTick struct{}

type asciiVideoModel struct {
	width, height int
	paused, ended bool
	frame         asciiFrame
	failure       error
	frames        <-chan asciiVideoFrameMsg
	demoFrame     int
}

func playASCIIVideo(ctx context.Context, args []string) error {
	if len(args) == 2 && args[0] == "--open" {
		id := agendaYouTubeID(args[1])
		if id == "" {
			return fmt.Errorf("provide a YouTube video link")
		}
		return openInBrowser("https://www.youtube.com/watch?v=" + id)
	}
	if len(args) != 1 {
		return fmt.Errorf("use dj ascii-video --demo, dj ascii-video FILE, or dj ascii-video --open YOUTUBE_URL")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := asciiVideoModel{width: 80, height: 24}
	if args[0] == "--demo" {
		m.frame = asciiDemoFrame(0)
	} else {
		if agendaYouTubeID(args[0]) != "" {
			return fmt.Errorf("YouTube frame access is pending platform validation. Use dj ascii-video --open YOUTUBE_URL for browser playback")
		}
		if strings.Contains(args[0], "://") {
			return fmt.Errorf("ASCII playback requires a local video file")
		}
		path, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("choose a readable regular video file")
		}
		frames, done, err := startASCIIVideoDecoder(ctx, path)
		if err != nil {
			return err
		}
		defer func() { cancel(); <-done }()
		m.frames = frames
	}
	final, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	if err != nil {
		return err
	}
	if result, ok := final.(asciiVideoModel); ok {
		return result.failure
	}
	return nil
}

func startASCIIVideoDecoder(ctx context.Context, path string) (<-chan asciiVideoFrameMsg, <-chan struct{}, error) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, nil, fmt.Errorf("install ffmpeg to play local video as ASCII")
	}
	// Use the display aspect ratio (including source pixel aspect) so
	// widescreen and anamorphic video retain their proportions.
	filter := fmt.Sprintf("fps=%d,scale='max(1,min(%d,%d*dar))':'max(1,min(%d,%d/dar))':eval=init,setsar=1,format=gray,pad=%d:%d:(ow-iw)/2:(oh-ih)/2",
		asciiFrameRate, asciiFrameWidth, asciiFrameHeight, asciiFrameHeight, asciiFrameWidth, asciiFrameWidth, asciiFrameHeight)
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error", "-protocol_whitelist", "file,pipe",
		"-format_whitelist", "mov,matroska,webm,avi,ogg,mpeg,mpegts,gif",
		"-i", path, "-map", "0:V:0", "-an", "-sn", "-dn", "-vf", filter,
		"-c:v", "rawvideo", "-threads:v", "1", "-f", "rawvideo", "pipe:1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return nil, nil, fmt.Errorf("could not start local video decoder")
	}
	frames := make(chan asciiVideoFrameMsg, 2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(frames)
		send := func(frame asciiVideoFrameMsg) bool {
			select {
			case frames <- frame:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for {
			pixels := make(asciiFrame, asciiFrameWidth*asciiFrameHeight)
			if _, err := io.ReadFull(stdout, pixels); err != nil {
				if waitErr := cmd.Wait(); ctx.Err() == nil && (waitErr != nil || !errors.Is(err, io.EOF)) {
					send(asciiVideoFrameMsg{err: fmt.Errorf("could not decode this local video")})
				}
				return
			}
			if !send(asciiVideoFrameMsg{pixels: pixels}) {
				_ = stdout.Close()
				_ = cmd.Wait()
				return
			}
		}
	}()
	return frames, done, nil
}

func tickASCIIVideo() tea.Cmd {
	return tea.Tick(time.Second/asciiFrameRate, func(time.Time) tea.Msg { return asciiVideoTick{} })
}

func (m asciiVideoModel) Init() tea.Cmd { return tickASCIIVideo() }

func (m asciiVideoModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case " ", "p":
			m.paused = !m.paused
		}
	case asciiVideoTick:
		if !m.paused && !m.ended {
			if m.frames == nil {
				m.demoFrame = (m.demoFrame + 1) % 240
				m.frame = asciiDemoFrame(m.demoFrame)
			} else {
				select {
				case frame, ok := <-m.frames:
					if !ok || frame.err != nil {
						m.ended, m.failure = true, frame.err
						if !ok && m.frame == nil {
							m.failure = fmt.Errorf("no video frames decoded")
						}
					} else {
						m.frame = frame.pixels
					}
				default:
				}
			}
		}
		return m, tickASCIIVideo()
	}
	return m, nil
}

func (m asciiVideoModel) View() string {
	status := "Space pause · q quit"
	switch {
	case m.failure != nil:
		status = "Decode error · q quit"
	case m.ended:
		status = "Video ended · q quit"
	case m.paused:
		status = "Space resume · q quit"
	case m.frame == nil:
		status = "Loading video · q quit"
	}
	if m.width < len([]rune(status)) {
		status = string([]rune(status)[:max(0, m.width)])
	}
	if m.frame == nil || m.height < 2 {
		return status
	}
	return renderASCIIFrame(m.frame, m.width, m.height-1) + "\n" + status
}

func renderASCIIFrame(frame asciiFrame, columns, rows int) string {
	if len(frame) != asciiFrameWidth*asciiFrameHeight || columns < 1 || rows < 1 {
		return ""
	}
	// Terminal cells are approximately twice as tall as they are wide.
	columns = min(columns, asciiFrameWidth)
	rows = min(rows, asciiFrameHeight/2)
	width := min(columns, max(1, rows*asciiFrameWidth*2/asciiFrameHeight))
	height := min(rows, max(1, width*asciiFrameHeight/(asciiFrameWidth*2)))
	const shades = " .:-=+*#%@"
	var out strings.Builder
	for y := range height {
		for x := range width {
			x0, x1 := x*asciiFrameWidth/width, (x+1)*asciiFrameWidth/width
			y0, y1 := y*asciiFrameHeight/height, (y+1)*asciiFrameHeight/height
			sum := 0
			for row := y0; row < y1; row++ {
				for col := x0; col < x1; col++ {
					sum += int(frame[row*asciiFrameWidth+col])
				}
			}
			out.WriteByte(shades[sum*(len(shades)-1)/(255*(x1-x0)*(y1-y0))])
		}
		if y+1 < height {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func asciiDemoFrame(step int) asciiFrame {
	frame := make(asciiFrame, asciiFrameWidth*asciiFrameHeight)
	cx := 20 + min(step, 240-step)
	for y := range asciiFrameHeight {
		for x := range asciiFrameWidth {
			dx, dy := x-cx, y-asciiFrameHeight/2
			r := dx*dx + dy*dy
			shade := 20 + x/5 + y/4
			if r < 275 {
				shade = 255 - r/2
			} else if (x+step)%24 < 2 || y%16 < 2 {
				shade += 42
			}
			frame[y*asciiFrameWidth+x] = byte(shade)
		}
	}
	return frame
}
