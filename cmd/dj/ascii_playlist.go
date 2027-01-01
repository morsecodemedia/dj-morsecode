package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type asciiPlaylist struct {
	ctx                context.Context
	paths              []string
	index, failures    int
	loop, onSongChange bool
	song               string
	cancel             context.CancelFunc
	done               <-chan struct{}
}

func (p *asciiPlaylist) stop() {
	if p.cancel != nil {
		p.cancel()
		<-p.done
		p.cancel, p.done = nil, nil
	}
}

func (m asciiVideoModel) selectAnimation(index int) asciiVideoModel {
	p := m.playlist
	p.stop()
	p.index = index
	m.frames, m.failure = nil, nil
	m.ended, m.received = false, false
	ctx, cancel := context.WithCancel(p.ctx)
	frames, done, err := startASCIIVideoDecoder(ctx, p.paths[index])
	if err != nil {
		cancel()
		m.failure, m.ended = err, true
		return m
	}
	p.cancel, p.done, m.frames = cancel, done, frames
	return m
}

func (m asciiVideoModel) stepAnimation(step int) asciiVideoModel {
	p := m.playlist
	if p == nil || len(p.paths) == 0 {
		return m
	}
	p.failures = 0
	return m.selectAnimation((p.index + step + len(p.paths)) % len(p.paths))
}

func (m asciiVideoModel) finishAnimation(err error) asciiVideoModel {
	p := m.playlist
	if err == nil && !m.received {
		err = fmt.Errorf("no video frames decoded")
	}
	if p != nil {
		p.stop()
		if err != nil {
			p.failures++
		} else {
			p.failures = 0
		}
		// Keep the current animation until a song change. As with manual
		// playback, loop can be disabled to hold the last frame instead.
		if p.onSongChange && err == nil {
			if p.loop {
				return m.selectAnimation(p.index)
			}
		} else if next := p.index + 1; p.failures < len(p.paths) &&
			(next < len(p.paths) || p.loop || p.onSongChange) {
			return m.selectAnimation(next % len(p.paths))
		}
	}
	m.ended, m.failure = true, err
	return m
}

func localAnimationPaths(path string) ([]string, error) {
	if strings.Contains(path, "://") {
		return nil, fmt.Errorf("ASCII playback requires a local video file or collection")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("choose a readable video file or animation folder")
	}
	if info.Mode().IsRegular() {
		return []string{absolute}, nil
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("choose a regular video file or animation folder")
	}
	entries, err := os.ReadDir(absolute)
	if err != nil {
		return nil, err
	}
	extensions := []string{".mp4", ".m4v", ".mov", ".mkv", ".webm", ".avi", ".ogv", ".ogg", ".mpg", ".mpeg", ".mpegts", ".ts", ".m2ts", ".gif"}
	var paths []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && slices.Contains(extensions, strings.ToLower(filepath.Ext(entry.Name()))) {
			paths = append(paths, filepath.Join(absolute, entry.Name()))
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no supported local animations in that folder")
	}
	return paths, nil
}

func (m asciiVideoModel) followSong(key string) asciiVideoModel {
	p := m.playlist
	if key == "" || key == p.song {
		return m
	}
	previous := p.song
	p.song = key
	if p.onSongChange && previous != "" && len(p.paths) > 1 {
		return m.stepAnimation(1)
	}
	return m
}

func (m model) animationSongKey(isRadio bool, trackID, artist, title string) string {
	if title == "" {
		return ""
	}
	if isRadio {
		return "radio\x00" + m.CurrentStationID + "\x00" +
			strings.ToLower(strings.Join(strings.Fields(artist), " ")) + "\x00" +
			strings.ToLower(strings.Join(strings.Fields(title), " "))
	}
	if m.SourceMedia.Kind == source.MediaTrack {
		return trackID
	}
	return ""
}

func (m model) openASCIIVisualizer() (tea.Model, tea.Cmd) {
	path := os.Getenv("DJ_MORSECODE_ANIMATIONS_DIR")
	support := asciiTerminalColor(os.Getenv("TERM"), os.Getenv("COLORTERM"))
	visual := asciiVideoModel{width: m.Width, height: m.Height, colorSupport: support, colorMode: support, embedded: true,
		playlist: &asciiPlaylist{ctx: context.Background()}}
	if path == "" {
		visual.frame = asciiDemoFrame(0)
	} else {
		paths, err := localAnimationPaths(path)
		if err != nil {
			m.PlaybackStatus = safeDiagnostic(err.Error())
			return m.leaveCommandMode(), nil
		}
		visual.playlist.paths = paths
		visual.playlist.loop, visual.playlist.onSongChange = true, true
		visual.playlist.song = m.animationSongKey(m.CurrentStationID != "", m.LastTrack, m.Song.Artist, m.Song.Title)
		visual = visual.selectAnimation(0)
	}
	m.ASCIIVisualizer = &visual
	return m.leaveCommandMode(), visual.Init()
}

func (m model) closeASCIIVisualizer() model {
	m.ASCIIVisualizer.playlist.stop()
	m.ASCIIVisualizer = nil
	return m.leaveCommandMode()
}

func (m model) updateASCIIVisualizer(msg tea.Msg) (tea.Model, tea.Cmd) {
	view := m.ASCIIVisualizer
	if key, ok := msg.(tea.KeyMsg); ok {
		if m.CommandMode == controls.ModeEnhancements {
			switch key.String() {
			case "v":
				return m.applyControlAction(controls.ActionToggleASCIIVisualizer)
			case "e", "esc":
				return m.leaveCommandMode(), nil
			case "q", "ctrl+c":
			default:
				return m, nil
			}
		}
		switch key.String() {
		case "e":
			return m.enterCommandMode(controls.ModeEnhancements), nil
		case "q", "esc", "ctrl+c":
			m = m.closeASCIIVisualizer()
			if key.String() == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		case "s":
			if len(view.playlist.paths) > 0 {
				view.playlist.onSongChange = !view.playlist.onSongChange
			}
			return m, nil
		}
	}
	next, cmd := view.Update(msg)
	visual := next.(asciiVideoModel)
	m.ASCIIVisualizer = &visual
	return m, cmd
}
