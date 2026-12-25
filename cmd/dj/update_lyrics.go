package main

import (
	"context"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
)

func (m model) lyricVersion() library.LyricVersion {
	return library.LyricVersion{
		Artist: m.Song.Artist, Title: m.Song.Title, Album: m.Song.Album, Duration: m.LyricsLookupDuration,
	}
}

func (m model) startLyricsLookup(artist, title string, duration time.Duration) (model, tea.Cmd) {
	m.LyricsLookupDuration = duration
	version := m.lyricVersion()
	if version.Rejected() {
		m.LyricsState = lyricsRejected
		return m, nil
	}
	if song, ok := version.Load(); ok {
		m.Song.Lyrics, m.Song.Timeline = song.Lyrics, song.Timeline
		m.LyricsState = lyricsLocal
		return m, nil
	}
	m.LyricsState = lyricsSearching
	return m, loadLRCLIBSong(m.LastTrack, artist, title, m.Song.Album, duration)
}

func (m model) updateLyrics(
	msg lrclibSongMsg,
) (tea.Model, tea.Cmd) {

	if msg.TrackID != m.LastTrack || m.LyricsState != lyricsSearching {
		return m, nil
	}

	if msg.Duration !=
		m.LyricsLookupDuration {
		return m, nil
	}

	if msg.Err != nil || len(msg.Song.Lyrics) == 0 && len(msg.Song.Timeline) == 0 {
		item := m.SourceMedia
		client := m.jellyfinFor(item)
		if client != nil && item.Ref.Source.Kind == source.KindJellyfin && item.Kind == source.MediaTrack {
			root := m.PlayingEntryID
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
				defer cancel()
				song, err := client.Lyrics(ctx, item)
				return jellyfinLyricsMsg{msg.TrackID, root, msg.Duration, song, err}
			}
		}
		m.LyricsState = lyricsUnavailable
		return m, nil
	}
	// Lyrics already returned by the provider are usable even if caching fails.
	m.lyricVersion().Store(msg.Content)

	m.Song.Lyrics = msg.Song.Lyrics
	m.Song.Timeline = msg.Song.Timeline
	m.LyricsState = lyricsRemote

	m.CurrentCue = player.CurrentCue(
		m.Song.Timeline,
		m.playbackPosition(),
	)

	return m, nil

}

type jellyfinLyricsMsg struct {
	TrackID  string
	Root     int64
	Duration time.Duration
	Song     music.Song
	Err      error
}

func (m model) updateJellyfinLyrics(msg jellyfinLyricsMsg) model {
	if msg.TrackID != m.LastTrack || msg.Root != m.PlayingEntryID || msg.Duration != m.LyricsLookupDuration || m.LyricsState != lyricsSearching {
		return m
	}
	if msg.Err != nil || msg.Song.Lyrics == "" && len(msg.Song.Timeline) == 0 {
		m.LyricsState = lyricsUnavailable
		return m
	}
	m.Song.Lyrics, m.Song.Timeline = msg.Song.Lyrics, msg.Song.Timeline
	m.LyricsState = lyricsJellyfin
	m.CurrentCue = player.CurrentCue(m.Song.Timeline, m.playbackPosition())
	return m
}
