package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) renderFollowMode() string {
	label := "Standing by"
	if station, ok := m.CurrentStation(); ok {
		label = station.Name
	} else if m.SourceMedia.Ref.Name != "" {
		label = m.SourceMedia.Ref.Name
	}
	idle := m.PlayingEntryID == 0 && m.homeActive()
	transport := "▶"
	switch {
	case m.PendingEntryID != 0:
		transport = "…"
		label = m.PlaybackStatus
	case idle:
		transport = "○"
	case m.LastPlayback.Paused:
		transport = "Ⅱ"
	}
	volume := fmt.Sprintf("%.0f%%", m.LastPlayback.Volume)
	if m.LastPlayback.Muted {
		volume = "Muted"
	}
	if idle || m.PendingEntryID != 0 {
		volume = ""
	}
	track := strings.Trim(strings.Join([]string{m.Song.Artist, m.Song.Title}, " – "), " –")
	width, height := m.Width, m.Height
	if width <= 0 {
		width = 72
	}
	if height <= 0 {
		height = 4
	}
	header := strings.TrimSpace(strings.Join([]string{transport, volume, label}, " "))
	if height == 1 && track != "" {
		header += " • " + track
	}
	lines := []string{header}
	if height >= 2 {
		lines = append(lines, track)
	}
	if m.CommandMode != controls.ModeNone {
		footer := strings.ReplaceAll(m.footerText(), "\n", " • ")
		if height <= 2 {
			lines[len(lines)-1] = footer
		} else {
			lines = append(lines, footer)
		}
	} else if height >= 3 {
		lines = append(lines, "c controls • t tune • esc expand")
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(ui.PlainLine(line), width, "…")
	}
	return strings.Join(lines, "\n")
}
