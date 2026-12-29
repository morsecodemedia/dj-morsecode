package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type localLyricImport struct {
	Mode, Track, Input, Path, Status string
	Scope                            string
	Offset                           int
	Draft                            library.LyricOverride
}

func readLyricDraft(path string) (library.LyricOverride, error) {
	info, err := os.Stat(path)
	if err != nil {
		return library.LyricOverride{}, err
	}
	if !info.Mode().IsRegular() {
		return library.LyricOverride{}, fmt.Errorf("choose a regular LRC file")
	}
	file, err := os.Open(path)
	if err != nil {
		return library.LyricOverride{}, err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, library.LyricImportLimit)
	if err != nil {
		return library.LyricOverride{}, err
	}
	draft := library.LyricOverride{Content: string(data)}
	song := draft.Song()
	if song.Lyrics == "" && len(song.Timeline) == 0 {
		return draft, fmt.Errorf("no readable lyrics in the file")
	}
	return draft, nil
}

func (m model) openLocalLyricImport() model {
	if m.LastTrack == "" || m.Song.Artist == "" || m.Song.Title == "" {
		return m
	}
	identity := m.localLyricIdentity()
	path, err := identity.Path()
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	m.LocalLyric = localLyricImport{Mode: "path", Track: m.LastTrack, Path: path, Scope: identity.Scope()}
	return m
}

func (m model) updateLocalLyricImport(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.LocalLyric
	if v.Track != m.LastTrack || key.String() == "esc" {
		*v = localLyricImport{}
		return m, nil
	}
	switch v.Mode {
	case "path":
		switch key.String() {
		case "ctrl+r":
			if path := m.effectiveImportedLyricPath(); path != "" {
				v.Path, v.Mode = path, "remove"
			} else {
				v.Status = "No imported override for this track."
			}
		case "enter":
			if strings.TrimSpace(v.Input) == "" {
				return m, nil
			}
			draft, err := readLyricDraft(strings.TrimSpace(v.Input))
			if err != nil {
				v.Status = err.Error()
			} else {
				v.Draft, v.Mode, v.Status = draft, "preview", ""
			}
		default:
			v.Input = editLine(v.Input, key)
		}
	case "preview":
		switch key.String() {
		case "left", "right":
			delta := 250 * time.Millisecond
			if key.String() == "left" {
				delta = -delta
			}
			v.Draft.Offset = min(time.Minute, max(-time.Minute, v.Draft.Offset+delta))
		case "up", "k":
			v.Offset = max(0, v.Offset-1)
		case "down", "j":
			v.Offset++
		case "enter":
			if m.SourceMedia.Ref.Source.Kind != source.KindLocal || m.CurrentStationID != "" {
				v.Status = "Cue seek is available for local playback."
				return m, nil
			}
			cues := v.Draft.Song().Timeline
			if len(cues) == 0 {
				v.Status = "This file has no timed cues."
				return m, nil
			}
			cue := cues[min(v.Offset, len(cues)-1)]
			if err := m.seekToMediaPosition(cue.Time); err != nil {
				v.Status = err.Error()
			} else {
				v.Status = fmt.Sprintf("Playing from %s", cue.Time)
			}
		case "s":
			if err := saveStateJSON(v.Path, v.Draft); err != nil {
				v.Status = err.Error()
				return m, nil
			}
			song := v.Draft.Song()
			m.Song.Lyrics, m.Song.Timeline, m.LyricsState = song.Lyrics, song.Timeline, lyricsUser
			m.CurrentCue = player.CurrentCue(m.Song.Timeline, m.lyricPlaybackPosition())
			*v = localLyricImport{}
		}
	case "remove":
		if key.String() == "y" {
			if err := os.Remove(v.Path); err != nil && !os.IsNotExist(err) {
				v.Status = err.Error()
				return m, nil
			}
			*v = localLyricImport{}
			if song, ok := m.loadLocalLyrics(); ok {
				m.Song.Lyrics, m.Song.Timeline, m.LyricsState = song.Lyrics, song.Timeline, lyricsUser
				m.CurrentCue = player.CurrentCue(m.Song.Timeline, m.lyricPlaybackPosition())
				return m, nil
			}
			m.Song.Lyrics, m.Song.Timeline, m.CurrentCue = "", nil, 0
			return m.startLyricsLookup(m.Song.Artist, m.Song.Title, m.LyricsLookupDuration)
		}
	}
	return m, nil
}

func (m model) renderLocalLyricImport() string {
	v := m.LocalLyric
	rows := []string{m.Song.Artist + " — " + m.Song.Title, v.Scope}
	footer := "enter preview • ctrl+r remove override • esc back"
	switch v.Mode {
	case "path":
		rows = append(rows, "LRC file path · "+v.Input+"▏")
	case "remove":
		rows = append(rows, "Remove the imported lyric override?")
		footer = "y remove • esc cancel"
	case "preview":
		footer = "←/→ timing • ↑/↓ cue • enter seek • s save • esc cancel"
		song := v.Draft.Song()
		rows = append(rows, fmt.Sprintf("Timing offset %+v", v.Draft.Offset))
		if song.Title != "" || song.Artist != "" {
			rows = append(rows, "File metadata · "+song.Artist+" — "+song.Title)
		}
		var contents []string
		for _, cue := range song.Timeline {
			contents = append(contents, fmt.Sprintf("%s · %s", cue.Time, cue.Text))
		}
		if len(contents) == 0 {
			contents = strings.Split(song.Lyrics, "\n")
		}
		count := m.visibleListRows(footer, len(rows)+1)
		start := min(v.Offset, max(0, len(contents)-count))
		for i, line := range contents[start:min(start+count, len(contents))] {
			if i+start == min(v.Offset, max(0, len(contents)-1)) {
				line = "▶ " + line
			}
			rows = append(rows, line)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("IMPORT LOCAL LYRICS", rows, m.Width, footer)
}

func (m model) localLyricIdentity() library.LyricIdentity {
	id := library.LyricIdentity{Artist: m.Song.Artist, Title: m.Song.Title, Album: m.Song.Album, Duration: m.Song.Duration}
	if m.EnrichmentStatus == metadata.MatchAccepted {
		id.RecordingID = musicBrainzRecordingID(m.EnrichmentMatch.Track)
	}
	return id
}

func (m model) loadLocalLyrics() (music.Song, bool) {
	id := m.localLyricIdentity()
	if song, ok := id.Load(); ok {
		return song, true
	}
	if id.RecordingID != "" {
		id.RecordingID = ""
		if song, ok := id.Load(); ok {
			return song, true
		}
	}
	if song, ok := library.LoadLyricFolders(filepath.SplitList(os.Getenv("DJ_MORSECODE_LYRIC_FOLDERS")), m.localLyricIdentity()); ok {
		return song, true
	}
	if m.SourceMedia.Ref.Source.Kind == source.KindLocal {
		if path, err := m.localPlaybackPath(m.SourceMedia); err == nil {
			if song, ok := library.LoadAdjacentLyrics(path); ok {
				return song, true
			}
		}
	}
	return library.LoadUserLyrics(id.Artist, id.Title)
}

func (m model) effectiveImportedLyricPath() string {
	id := m.localLyricIdentity()
	candidates := []library.LyricIdentity{id}
	if id.RecordingID != "" {
		id.RecordingID = ""
		candidates = append(candidates, id)
	}
	if id.Album != "" || id.Duration > 0 {
		id.Album, id.Duration = "", 0
		candidates = append(candidates, id)
	}
	for _, candidate := range candidates {
		if _, ok := candidate.Load(); ok {
			path, _ := candidate.Path()
			return path
		}
	}
	return ""
}
