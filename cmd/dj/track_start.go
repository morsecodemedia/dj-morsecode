package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

func (m model) startTrack(
	resolved playbackTrack,
	isRadio bool,
) (tea.Model, tea.Cmd) {

	m = m.clearTrackNote().cancelLyricsLookup().cancelRadioPublisherLookup()
	m.TrackPopups = trackPopups{}
	m.RadioTrackGeneration++
	m.RecordingLyricOffset = 0
	m.RadioLyricsLiveVersion = false
	m.RadioLyricDisplayRecorded = false
	m.PublisherRecordingVerified = false
	m.LyricMatchReason = ""
	m.LyricProviderRecordID = 0
	m.LocalLyric = localLyricImport{}
	m.PersonalTrackNote = metadata.TrackNote{}
	if !m.PersonalNoteEditor.Library {
		m.PersonalNoteEditor = personalDJNoteEditor{}
	}
	track := resolved.Track
	if m.ASCIIVisualizer != nil && (!isRadio || resolved.Observed) {
		visual := m.ASCIIVisualizer.followSong(m.animationSongKey(isRadio, resolved.TrackID, track.Artist, track.Title))
		m.ASCIIVisualizer = &visual
	}

	m.Song = music.Song{
		Title:    track.Title,
		Artist:   track.Artist,
		Album:    resolved.Album,
		Duration: resolved.Duration,
	}

	m.CurrentCue = 0
	m.LyricsLookupDuration = 0
	m.LyricsState = lyricsUnavailable

	m.EnrichmentMatch =
		metadata.EnrichmentMatch{}

	m.EnrichmentStatus = metadata.MatchNone
	m.TrackContext =
		metadata.TrackContext{}

	if track.Artist == "" || track.Title == "" {
		m.LastTrack = resolved.TrackID
		return m, tick()
	}

	enrichmentDuration :=
		time.Duration(0)

	if isRadio &&
		m.PlaybackItem.Duration > 0 {

		enrichmentDuration =
			m.PlaybackItem.Duration

	} else if !isRadio {

		enrichmentDuration =
			resolved.Duration

	}

	enrichmentItem :=
		metadata.PlaybackItem{
			Type: metadata.PlaybackTrack,

			Artist: track.Artist,
			Title:  track.Title,

			Duration: enrichmentDuration,
		}

	enrichmentCmd := enrichTrack(
		m.EnrichmentService,
		resolved.TrackID,
		enrichmentItem,
		m.RadioTrackGeneration,
	)

	song, ok := m.loadLocalLyrics()
	if ok {
		m.Song.Lyrics = song.Lyrics
		m.Song.Timeline = song.Timeline
		m.LyricsState = lyricsUser

		m.LastTrack =
			resolved.TrackID

		return m, tea.Batch(
			tick(),
			enrichmentCmd,
		)
	}

	m.LastTrack =
		resolved.TrackID

	m.LyricsLookupDuration =
		resolved.Duration

	if !isRadio &&
		resolved.Duration <= 0 {

		m.LyricsState =
			lyricsSearching

		return m, tea.Batch(
			tick(),
			enrichmentCmd,
		)

	}

	var publisherCmd tea.Cmd
	if isRadio {
		m, publisherCmd = m.lookupRadioPublisherLyrics()
	}
	m, lyricsCmd := m.startLyricsLookup(track.Artist, track.Title, resolved.Duration)
	return m, tea.Batch(
		tick(),
		lyricsCmd,
		enrichmentCmd,
		publisherCmd,
	)

}
