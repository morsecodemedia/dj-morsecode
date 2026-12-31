package main

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/lrclib"
	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func (m model) lyricVersion() library.LyricVersion {
	return library.LyricVersion{
		Artist: m.Song.Artist, Title: m.Song.Title, Album: m.Song.Album, Duration: m.LyricsLookupDuration,
	}
}

func (m model) cancelLyricsLookup() model {
	if m.LyricsCancel != nil {
		m.LyricsCancel()
		m.LyricsCancel = nil
	}
	m.LyricsRequest++
	m.RadioLyricsProvisional = false
	m.LyricProviderRecordID, m.LyricMatchReason = 0, ""
	return m
}

func (m model) startLyricsLookup(artist, title string, duration time.Duration) (model, tea.Cmd) {
	m = m.cancelLyricsLookup()
	m.LyricsLookupDuration = duration
	version := m.lyricVersion()
	if version.Rejected() {
		m.LyricsState = lyricsRejected
		return m, nil
	}
	preferred := 0
	if m.CurrentStationID != "" && m.EnrichmentStatus == metadata.MatchAccepted {
		preferred = recordingLyricChoice(musicBrainzRecordingID(m.EnrichmentMatch.Track))
	}
	if song, ok := version.Load(); ok && preferred == 0 {
		m.Song.Lyrics, m.Song.Timeline = song.Lyrics, song.Timeline
		m.LyricsState = lyricsLocal
		return m, nil
	}
	m.LyricsState = lyricsSearching
	if m.CurrentStationID != "" {
		ctx, cancel := context.WithCancel(context.Background())
		m.LyricsCancel = cancel
		trackID, album, request := m.LastTrack, m.Song.Album, m.LyricsRequest
		return m, func() tea.Msg {
			_, key := lyricMissKeys(artist, title, album, duration)
			message := lrclibSongMsg{TrackID: trackID, Request: request, Duration: duration}
			if preferred == 0 && hasRecentLyricMiss(key, time.Now()) {
				message.MatchReason = "recent provider miss; lookup paused temporarily"
				return message
			}
			ctx, stop := context.WithTimeout(ctx, 8*time.Second)
			defer stop()
			match, err := lrclib.NewClient().FindPreferredRadioLyrics(ctx, artist, title, album, duration, preferred)
			if err == nil && match.Missing && ctx.Err() == nil {
				rememberLyricMiss(key, time.Now())
			}
			message.Content, message.Song, message.Provisional, message.Err = match.Content, lyrics.FromString(match.Content), !match.Timed, err
			message.RadioResponse, message.RadioMissing = true, match.Missing
			message.ReviewedChoice = preferred > 0 && match.RecordID == preferred
			message.ProviderRecordID, message.MatchReason = match.RecordID, match.Reason
			if err != nil {
				message.MatchReason = "provider lookup failed"
			}
			return message
		}
	}
	return m, loadLRCLIBSong(m.LastTrack, artist, title, m.Song.Album, duration)
}

func (m model) updateLyrics(
	msg lrclibSongMsg,
) (tea.Model, tea.Cmd) {

	if msg.TrackID != m.LastTrack || m.LyricsState != lyricsSearching ||
		(m.CurrentStationID != "" && msg.Request != m.LyricsRequest) {
		return m, nil
	}

	if msg.Duration != m.LyricsLookupDuration {
		return m, nil
	}
	m.LyricProviderRecordID, m.LyricMatchReason = msg.ProviderRecordID, msg.MatchReason
	if m.ObservationHistory != nil && !m.ObservationHistory.Paused {
		now := time.Now()
		_ = recordLyricCoverage(m.CurrentStationID, msg, now)
		if m.CurrentStationID != "" {
			_ = recordLyricTriage(m.Song.Artist, m.Song.Title, m.Song.Album, msg, now)
		}
	}

	if m.LyricsCancel != nil {
		m.LyricsCancel()
		m.LyricsCancel = nil
	}
	if msg.Err != nil || len(msg.Song.Lyrics) == 0 && len(msg.Song.Timeline) == 0 {
		if m.CurrentStationID != "" && m.Song.Lyrics != "" {
			m.LyricsState, m.RadioLyricsProvisional = lyricsRemote, true
			return m, nil
		}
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
	if !msg.Provisional && !msg.ReviewedChoice {
		m.lyricVersion().Store(msg.Content)
	}
	m.RadioLyricsProvisional = msg.Provisional

	m.Song.Lyrics = msg.Song.Lyrics
	m.Song.Timeline = msg.Song.Timeline
	m.LyricsState = lyricsRemote

	m.CurrentCue = player.CurrentCue(
		m.Song.Timeline,
		m.lyricPlaybackPosition(),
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
	m.CurrentCue = player.CurrentCue(m.Song.Timeline, m.lyricPlaybackPosition())
	return m
}

func (m model) radioLyricMatchStatus() string {
	switch {
	case m.RadioLyricsClock.backupMismatch:
		return "reviewed backup metadata mismatch; plain lyrics only"
	case m.RadioLyricsLiveVersion:
		return "publisher marked a live performance"
	case m.LyricsState == lyricsSearching:
		return "lookup pending"
	case m.RadioLyricsProvisional:
		return "plain lyrics only; recording or cue timing unconfirmed"
	case len(m.Song.Timeline) == 0:
		return "timed lyrics unavailable"
	case !m.RadioLyricsClock.anchored:
		return "timed lyrics available; no current playback anchor"
	default:
		return "timed lyrics and playback anchor available"
	}
}
