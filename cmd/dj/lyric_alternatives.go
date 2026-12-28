package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/lrclib"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type lyricPicker struct {
	Open            bool
	Request         uint64
	TrackID, Status string
	Items           []lrclib.Result
	Index           int
}

type lyricAlternativesMsg struct {
	Request uint64
	Items   []lrclib.Result
	Err     error
}

func (m model) updateTrackContextKey(key string) (tea.Model, tea.Cmd) {
	if m.ArtistCredits.Open && m.ArtistCredits.TrackID == m.LastTrack {
		return m.updateArtistCreditsKey(key)
	}
	if m.LyricPicker.Open && m.LyricPicker.TrackID == m.LastTrack {
		return m.updateLyricPickerKey(key), nil
	}
	switch key {
	case "i":
		return m.openLocalLyricImport(), nil
	case "n":
		return m.openPersonalDJNote(), nil
	case "c":
		if len(m.TrackContext.Credits) > 0 {
			m.ArtistCredits = artistCreditsView{Open: true, TrackID: m.LastTrack, Request: m.ArtistCredits.Request + 1}
			return m, nil
		}
	case "r":
		if m.LyricsState == lyricsRejected {
			if err := m.lyricVersion().Restore(); err != nil {
				m.PlaybackStatus = err.Error()
				return m, nil
			}
			return m.startLyricsLookup(m.Song.Artist, m.Song.Title, m.LyricsLookupDuration)
		}
	case "a":
		if m.Song.Artist != "" && m.Song.Title != "" && m.LyricsState != lyricsUser {
			request, artist, title := m.LyricPicker.Request+1, m.Song.Artist, m.Song.Title
			m.LyricPicker = lyricPicker{Open: true, Request: request, TrackID: m.LastTrack, Status: "Searching LRCLIB…"}
			return m, func() tea.Msg {
				results, err := lrclib.NewClient().Search(artist, title)
				var items []lrclib.Result
				for _, item := range results {
					if !strings.EqualFold(strings.TrimSpace(item.ArtistName), strings.TrimSpace(artist)) ||
						!(strings.EqualFold(strings.TrimSpace(item.TrackName), strings.TrimSpace(title)) ||
							strings.HasPrefix(strings.ToLower(item.TrackName), strings.ToLower(title)+" (")) ||
						strings.TrimSpace(item.PlainLyrics) == "" && strings.TrimSpace(item.SyncedLyrics) == "" {
						continue
					}
					items = append(items, item)
					if len(items) == 30 {
						break
					}
				}
				return lyricAlternativesMsg{request, items, err}
			}
		}
	}
	return m.updateTrackDetails(key), nil
}

func (m model) updateLyricAlternatives(msg lyricAlternativesMsg) model {
	p := &m.LyricPicker
	if !p.Open || p.TrackID != m.LastTrack || p.Request != msg.Request {
		return m
	}
	p.Items, p.Status = msg.Items, ""
	if msg.Err != nil {
		p.Status = "Could not load alternate lyrics."
	} else if len(p.Items) == 0 {
		p.Status = "No alternate lyrics found."
	}
	return m
}

func (m model) updateLyricPickerKey(key string) model {
	p := &m.LyricPicker
	switch key {
	case "esc":
		p.Open = false
	case "up", "k":
		p.Index = max(0, p.Index-1)
	case "down", "j":
		p.Index = min(p.Index+1, max(0, len(p.Items)-1))
	case "enter":
		if p.Index >= len(p.Items) {
			return m
		}
		chosen := p.Items[p.Index]
		content := chosen.SyncedLyrics
		if strings.TrimSpace(content) == "" {
			content = chosen.PlainLyrics
		}
		song := lrclib.Song(chosen)
		if len(song.Timeline) == 0 && song.Lyrics == "" {
			p.Status = "The selected lyrics have no readable text."
			return m
		}
		if err := m.lyricVersion().Choose(content); err != nil {
			p.Status = err.Error()
			return m
		}
		m.Song.Lyrics, m.Song.Timeline, m.LyricsState = song.Lyrics, song.Timeline, lyricsLocal
		m.CurrentCue = player.CurrentCue(song.Timeline, m.lyricPlaybackPosition())
		p.Open = false
	}
	return m
}

func (m model) renderLyricPicker() string {
	p := m.LyricPicker
	const footer = "enter use lyrics • ↑/↓ move • esc back"
	reserved := 0
	if p.Status != "" {
		reserved++
	}
	count := m.visibleListRows(footer, reserved)
	start := min(max(0, p.Index-count/2), max(0, len(p.Items)-count))
	var rows []string
	for i, item := range p.Items[start:min(len(p.Items), start+count)] {
		label := fmt.Sprintf("%s • %s • %s", item.TrackName, item.AlbumName, time.Duration(item.Duration*float64(time.Second)).Round(time.Second))
		if i+start == p.Index {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	if p.Status != "" {
		rows = append(rows, p.Status)
	}
	return ui.RenderWrappedControls("ALTERNATE LYRICS", rows, m.Width, footer)
}
