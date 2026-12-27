package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) renderCompactNowPlaying(station string) string {
	state := "Playing"
	if m.LastPlayback.Paused {
		state = "Paused"
	}
	if m.LastPlayback.Muted {
		state += " · muted"
	}
	if station == "" {
		station = m.SourceMedia.Title
	}
	track := strings.Trim(strings.Join([]string{m.Song.Artist, m.Song.Title}, " — "), " —")
	if track == "" {
		track = station
	}
	if track == "" {
		track = "Waiting for track details"
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	if m.Height == 1 {
		return ansi.Truncate(ui.PlainLine(state+" · "+track), width, "…")
	}
	rows := []string{track}
	detail := fmt.Sprintf("%s · %.0f%%", state, m.LastPlayback.Volume)
	if station != "" && station != track {
		detail += " · " + station
	}
	rows = append(rows, detail)
	if m.DJNote != "" && m.Height >= 3 {
		rows = append([]string{track, m.DJNote}, rows[1:]...)
	}
	if m.Height >= 4 && len(m.MediaQueue) > 0 {
		item := m.MediaQueue[0]
		rows = append(rows, "Next · "+item.Title+" · "+fmt.Sprint(len(m.MediaQueue))+" queued")
	}
	if m.Height >= 5 {
		if show := m.compactShow(); show != "" {
			rows = append(rows, show)
		}
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	if song := m.playbackLyricsSong(); m.LyricsVisible && m.CurrentCue >= 0 && m.CurrentCue < len(song.Timeline) {
		rows = append(rows, song.Timeline[m.CurrentCue].Text)
	}
	footer := "c controls • t tune • Ctrl+K commands • q quit"
	if m.CommandMode != controls.ModeNone {
		footer = strings.ReplaceAll(m.footerText(), "\n", " • ")
	}
	controls := ui.ControlLines(footer, width)
	if m.Height == 2 {
		rows[0] = state + " · " + rows[0]
		rows = rows[:1]
		controls = controls[:1]
	} else {
		controls = controls[:min(len(controls), m.Height-2)]
		rows = rows[:min(len(rows), m.Height-len(controls))]
	}
	rows = append(rows, controls...)
	for i, row := range rows {
		rows[i] = ansi.Truncate(ui.PlainLine(row), width, "…")
	}
	return strings.Join(rows, "\n")
}
