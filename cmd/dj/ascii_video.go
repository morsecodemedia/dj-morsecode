package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	asciiFrameWidth  = 480
	asciiFrameHeight = 288
	asciiFrameRate   = 18
	asciiFrameBytes  = asciiFrameWidth * asciiFrameHeight * 3
	asciiDecodeLimit = 720
)

type asciiFrame []byte

type asciiVideoFrameMsg struct {
	pixels        asciiFrame
	width, height int
	err           error
}

type asciiVideoTick struct{ playlist *asciiPlaylist }

type asciiVideoModel struct {
	playlist                *asciiPlaylist
	embedded                bool
	enhancements            bool
	width, height           int
	paused, ended, received bool
	frame                   asciiFrame
	frameWidth, frameHeight int
	blocks                  bool
	failure                 error
	frames                  <-chan asciiVideoFrameMsg
	demoFrame               int
	colorMode               asciiColorMode
	colorSupport            asciiColorMode
}

func playASCIIVideo(ctx context.Context, args []string) error {
	if len(args) == 2 && args[0] == "--open" {
		id := agendaYouTubeID(args[1])
		if id == "" {
			return fmt.Errorf("provide a YouTube video link")
		}
		return openInBrowser("https://www.youtube.com/watch?v=" + id)
	}
	loop := len(args) == 2 && args[0] == "--loop"
	if loop {
		args = args[1:]
	}
	if len(args) != 1 {
		return fmt.Errorf("use dj ascii-video --demo, dj ascii-video [--loop] FILE_OR_FOLDER, or dj ascii-video --open YOUTUBE_URL")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	support := asciiTerminalColor(os.Getenv("TERM"), os.Getenv("COLORTERM"))
	m := asciiVideoModel{width: 80, height: 24, colorSupport: support, colorMode: support}
	if args[0] == "--demo" {
		m.frame = asciiDemoFrame(0)
	} else {
		if agendaYouTubeID(args[0]) != "" {
			return fmt.Errorf("YouTube frame access is pending platform validation. Use dj ascii-video --open YOUTUBE_URL for browser playback")
		}
		paths, err := localAnimationPaths(args[0])
		if err != nil {
			return err
		}
		m.playlist = &asciiPlaylist{ctx: ctx, paths: paths, loop: loop}
		m = m.selectAnimation(0)
		defer m.playlist.stop()
		if m.failure != nil {
			return m.failure
		}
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
	filter := fmt.Sprintf("fps=%d,scale='max(2,min(%d,%d*dar))':'max(2,min(%d,%d/dar))':eval=init,setsar=1,format=rgb24",
		asciiFrameRate, asciiDecodeLimit, asciiDecodeLimit, asciiDecodeLimit, asciiDecodeLimit)
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error", "-protocol_whitelist", "file,pipe",
		"-format_whitelist", "mov,matroska,webm,avi,ogg,mpeg,mpegts,gif",
		"-i", path, "-map", "0:V:0", "-an", "-sn", "-dn", "-vf", filter,
		"-c:v", "ppm", "-threads:v", "1", "-f", "image2pipe", "pipe:1")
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
		reader := bufio.NewReaderSize(stdout, 1024)
		for {
			frame, err := readASCIIImage(reader)
			if err != nil {
				_ = stdout.Close()
				if waitErr := cmd.Wait(); ctx.Err() == nil && (waitErr != nil || !errors.Is(err, io.EOF)) {
					send(asciiVideoFrameMsg{err: fmt.Errorf("could not decode this local video")})
				}
				return
			}
			if !send(frame) {
				_ = stdout.Close()
				_ = cmd.Wait()
				return
			}
		}
	}()
	return frames, done, nil
}

func readASCIIImage(reader *bufio.Reader) (asciiVideoFrameMsg, error) {
	magic, err := reader.ReadSlice('\n')
	if err != nil {
		if len(magic) != 0 && errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return asciiVideoFrameMsg{}, err
	}
	if string(magic) != "P6\n" {
		return asciiVideoFrameMsg{}, fmt.Errorf("invalid video frame header")
	}
	dimensions, err := reader.ReadSlice('\n')
	if err != nil {
		return asciiVideoFrameMsg{}, io.ErrUnexpectedEOF
	}
	var width, height int
	if _, err := fmt.Sscan(string(dimensions), &width, &height); err != nil ||
		width < 2 || height < 2 || width > asciiDecodeLimit || height > asciiDecodeLimit {
		return asciiVideoFrameMsg{}, fmt.Errorf("invalid video frame dimensions")
	}
	depth, err := reader.ReadSlice('\n')
	if err != nil || string(depth) != "255\n" {
		return asciiVideoFrameMsg{}, fmt.Errorf("invalid video frame depth")
	}
	pixels := make(asciiFrame, width*height*3)
	if _, err := io.ReadFull(reader, pixels); err != nil {
		return asciiVideoFrameMsg{}, io.ErrUnexpectedEOF
	}
	return asciiVideoFrameMsg{pixels: pixels, width: width, height: height}, nil
}

func (m asciiVideoModel) Init() tea.Cmd {
	return tea.Tick(time.Second/asciiFrameRate, func(time.Time) tea.Msg { return asciiVideoTick{playlist: m.playlist} })
}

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
		case "n", "right":
			m = m.stepAnimation(1)
		case "left":
			m = m.stepAnimation(-1)
		case "l":
			if m.playlist != nil && len(m.playlist.paths) > 0 {
				m.playlist.loop = !m.playlist.loop
				if m.ended && m.playlist.loop {
					m = m.stepAnimation(0)
				}
			}
		case "b":
			if m.colorSupport != asciiMono {
				m.blocks = !m.blocks
				m.colorMode = m.colorSupport
			}
		case "c":
			if m.colorMode == asciiMono {
				m.colorMode = m.colorSupport
			} else {
				m.colorMode = asciiMono
			}
		}
	case asciiVideoTick:
		if msg.playlist != m.playlist {
			return m, nil
		}
		if !m.paused && !m.ended {
			if m.frames == nil {
				m.demoFrame = (m.demoFrame + 1) % asciiDemoLoop
				m.frame = asciiDemoFrame(m.demoFrame)
			} else {
				select {
				case frame, ok := <-m.frames:
					if !ok || frame.err != nil {
						m = m.finishAnimation(frame.err)
					} else {
						m.frame, m.frameWidth, m.frameHeight = frame.pixels, frame.width, frame.height
						m.received = true
					}
				default:
				}
			}
		}
		return m, m.Init()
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
	if m.colorSupport != asciiMono && m.failure == nil && !m.ended {
		switch {
		case m.colorMode == asciiMono:
			status += " · c color"
		case m.blocks:
			status += " · b glyphs · c mono"
		default:
			status += " · b blocks · c mono"
		}
	}
	if m.embedded {
		status = "e enhancements · " + strings.ReplaceAll(status, "q quit", "Esc back")
	}
	if p := m.playlist; p != nil && len(p.paths) > 0 {
		if len(p.paths) > 1 {
			status += fmt.Sprintf(" · %d/%d · n next", p.index+1, len(p.paths))
		}
		if p.loop {
			status += " · l loop on"
		} else {
			status += " · l loop off"
		}
		if m.embedded {
			if p.onSongChange {
				status += " · s song sync on"
			} else {
				status += " · s song sync off"
			}
		}
	}
	if m.enhancements {
		status = "ENHANCEMENTS · v turn ASCII visualizer off · Esc back"
	}
	if m.width < len([]rune(status)) {
		status = string([]rune(status)[:max(0, m.width)])
	}
	if m.frame == nil || m.height < 2 {
		return status
	}
	width, height := m.frameWidth, m.frameHeight
	if width == 0 {
		width, height = asciiFrameWidth, asciiFrameHeight
	}
	return renderTerminalFrame(m.frame, width, height, m.width, m.height-1, m.colorMode, m.blocks) + "\n" + status
}
