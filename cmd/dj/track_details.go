package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) updateTrackDetails(key string) model {
	switch key {
	case "esc", "t":
		m.TrackDetailsOpen = false
	case "up", "k":
		m.TrackDetailsOffset = max(0, m.TrackDetailsOffset-1)
	case "down", "j":
		m.TrackDetailsOffset = min(m.TrackDetailsOffset+1, max(0, len(m.trackDetailsRows())-m.visibleListRows(m.trackDetailsControls(), 0)))
	case "x":
		if m.LyricsState == lyricsRemote || m.LyricsState == lyricsLocal {
			if err := m.lyricVersion().Reject(); err != nil {
				m.PlaybackStatus = "Could not save lyric rejection: " + err.Error()
				return m
			}
			m.Song.Lyrics, m.Song.Timeline = "", nil
			m.CurrentCue = 0
			m.LyricsState = lyricsRejected
		}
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
	if m.SourceMedia.Valid() && m.SourceMedia.Ref.Source.Kind != source.KindLocal {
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
	rows = append(rows, m.lyricDetails()...)
	if artist := m.TrackContext.Artist; artist.Name != "" {
		rows = append(rows, "Artist profile  "+artist.Name+"  [MusicBrainz]")
		for _, detail := range []struct{ label, value string }{
			{"Type", artist.Type}, {"Associated with", artist.Area}, {"Background", artist.Disambiguation},
		} {
			if detail.value != "" {
				text := ui.PlainLine(detail.label + "  " + detail.value)
				rows = append(rows, strings.Split(ansi.Wrap(text, width, ""), "\n")...)
			}
		}
		if artist.Begin != "" {
			label := "Begin date"
			if artist.Type == "Group" {
				label = "Formed"
			}
			value := artist.Begin
			if artist.BeginArea != "" {
				value += "  •  " + artist.BeginArea
			}
			rows = append(rows, label+"  "+value)
		} else if artist.BeginArea != "" {
			rows = append(rows, "Place of origin  "+artist.BeginArea)
		}
		rows = append(rows, strings.Split(ansi.Hardwrap(artist.URL, width, true), "\n")...)
	}
	notes := m.TrackContext.Notes
	if m.PersonalTrackNote.Text != "" {
		notes = append(slices.Clone(notes), m.PersonalTrackNote)
	}
	for _, note := range notes {
		text := ui.PlainLine("DJ Note  " + note.Text)
		rows = append(rows, strings.Split(ansi.Wrap(text, width, ""), "\n")...)
		rows = append(rows, "Source  "+note.Source)
		rows = append(rows, strings.Split(ansi.Hardwrap(note.URL, width, true), "\n")...)
	}
	for _, credit := range m.TrackContext.Credits {
		text := ui.PlainLine(credit.Role + "  " + credit.Name + "  [MusicBrainz]")
		rows = append(rows, strings.Split(ansi.Wrap(text, width, ""), "\n")...)
		rows = append(rows, strings.Split(ansi.Hardwrap(credit.URL, width, true), "\n")...)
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
	if m.LocalLyric.Mode != "" {
		return m.renderLocalLyricImport()
	}
	if m.PersonalNoteEditor.Step != "" {
		return m.renderPersonalDJNote()
	}
	if m.ArtistCredits.Open && m.ArtistCredits.TrackID == m.LastTrack {
		return m.renderArtistCredits()
	}
	if m.LyricPicker.Open && m.LyricPicker.TrackID == m.LastTrack {
		return m.renderLyricPicker()
	}
	rows := m.trackDetailsRows()
	footer := m.trackDetailsControls() + " • C connections"
	count := m.visibleListRows(footer, 0)
	offset := min(m.TrackDetailsOffset, max(0, len(rows)-count))
	return ui.RenderWrappedControls("TRACK CONTEXT", rows[offset:min(len(rows), offset+count)], m.Width, footer)
}

func (m model) trackDetailsControls() string {
	footer := "↑/↓ scroll • esc back"
	if m.Song.Artist != "" && m.Song.Title != "" {
		footer = "i import LRC • " + footer
	}
	if m.EnrichmentStatus == metadata.MatchAccepted && musicBrainzRecordingID(m.EnrichmentMatch.Track) != "" {
		footer = "n personal note • " + footer
	}
	if m.LyricsState == lyricsLocal || m.LyricsState == lyricsRemote {
		footer = "x reject lyrics • " + footer
	}
	if m.Song.Title != "" && m.Song.Artist != "" && m.LyricsState != lyricsUser {
		footer = "a alternate lyrics • " + footer
	}
	if m.LyricsState == lyricsRejected {
		footer = "r undo rejection • " + footer
	}
	if len(m.TrackContext.Credits) > 0 {
		footer = "c artist credits • " + footer
	}
	if m.Height > 0 && m.Height <= 9 {
		footer = strings.ReplaceAll(footer, "alternate lyrics", "versions")
		footer = strings.ReplaceAll(footer, "artist credits", "credits")
		footer = strings.ReplaceAll(footer, "undo rejection", "undo")
	}
	return footer
}

func (m model) lyricDetails() []string {
	var origin string
	switch m.LyricsState {
	case lyricsUser:
		origin = "User-managed local LRC"
	case lyricsLocal:
		origin = "LRCLIB local cache"
	case lyricsRemote:
		origin = "LRCLIB provider"
	case lyricsJellyfin:
		origin = "Jellyfin library"
	case lyricsSearching:
		return []string{"Lyrics  Searching LRCLIB"}
	case lyricsRejected:
		return []string{"Lyrics  Rejected for this version"}
	default:
		return []string{"Lyrics  Unavailable"}
	}
	format := "Plain text"
	if len(m.Song.Timeline) > 0 {
		format = "Synchronized"
	}
	return []string{"Lyrics  " + origin + "  •  " + format}
}
