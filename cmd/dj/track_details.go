package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) updateTrackDetails(key string) model {
	switch key {
	case "esc", "t":
		m.TrackDetailsOpen = false
	case "up", "k":
		m.TrackDetailsOffset = max(0, m.TrackDetailsOffset-1)
	case "down", "j":
		m.TrackDetailsOffset = min(m.TrackDetailsOffset+1, max(0, len(m.trackDetailsRows())-m.infoListRows()))
	}
	return m
}

func (m model) trackDetailsRows() []string {
	if m.Song.Title == "" {
		return []string{"No track metadata available."}
	}
	origin := "Playback metadata"
	if provider := metadata.DetectSource(m.PlaybackItem.SourceFields); provider != "" {
		origin += " / " + string(provider)
	}
	titleOrigin, artistOrigin := origin, origin
	if m.SourceMedia.Valid() {
		if m.SourceMedia.Title != "" {
			titleOrigin = string(m.SourceMedia.Ref.Source.Kind) + " catalog"
		}
		if m.SourceMedia.Artist != "" {
			artistOrigin = string(m.SourceMedia.Ref.Source.Kind) + " catalog"
		}
	}
	rows := []string{
		fmt.Sprintf("Track  %s  [%s]", m.Song.Title, titleOrigin),
		fmt.Sprintf("Artist  %s  [%s]", m.Song.Artist, artistOrigin),
	}
	if m.Song.Album != "" {
		rows = append(rows, fmt.Sprintf("Album  %s  [%s]", m.Song.Album, origin))
	}
	match := m.EnrichmentMatch
	switch m.EnrichmentStatus {
	case metadata.MatchAmbiguous:
		rows = append(rows, "Recording match uncertain (multiple candidates).")
	case metadata.MatchAccepted:
		rows = append(rows, fmt.Sprintf("Recording  %s – %s  [%s, match score %.0f%%]",
			match.Track.Artist, match.Track.Title, match.Provider, match.Confidence*100))
		for _, id := range match.Track.Identifiers {
			rows = append(rows, fmt.Sprintf("%s  %s  [%s]", id.Scheme, id.Value, match.Provider))
		}
	default:
		rows = append(rows, "No confirmed recording match.")
	}
	release := m.TrackContext.Release
	if release.Title != "" || release.Date != "" {
		rows = append(rows, fmt.Sprintf("Release  %s  %s  [%s]", release.Title, release.Date, release.Provider))
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	for _, note := range m.TrackContext.Notes {
		text := ui.PlainLine("DJ Note  " + note.Text)
		rows = append(rows, strings.Split(ansi.Wrap(text, width, ""), "\n")...)
		rows = append(rows, "Source  "+note.Source)
		rows = append(rows, strings.Split(ansi.Hardwrap(note.URL, width, true), "\n")...)
	}
	for _, tag := range m.TrackContext.Tags {
		scope := "track"
		if tag.TrackCount == 0 {
			scope = "artist"
		} else if tag.ArtistCount > 0 {
			scope = "track and artist"
		}
		rows = append(rows, fmt.Sprintf("Tag  %s  [%s, %s]", tag.Name, strings.Join(tag.Providers, ", "), scope))
	}
	return rows
}

func (m model) renderTrackDetails() string {
	rows := m.trackDetailsRows()
	count := m.infoListRows()
	offset := min(m.TrackDetailsOffset, max(0, len(rows)-count))
	return ui.RenderInfoList("TRACK CONTEXT", rows[offset:min(len(rows), offset+count)], m.Width, "↑/↓ scroll • esc back")
}
