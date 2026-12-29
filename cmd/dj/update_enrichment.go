package main

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func (m model) updateEnrichment(
	msg enrichmentMsg,
) (tea.Model, tea.Cmd) {

	if msg.Err != nil {
		return m, nil
	}

	if msg.TrackID != m.LastTrack || (msg.Generation != 0 && msg.Generation != m.RadioTrackGeneration) {
		return m, nil
	}

	if m.PublisherRecordingVerified && !msg.PublisherVerified || msg.PublisherVerified && msg.Status != metadata.MatchAccepted {
		return m, nil
	}
	m.PublisherRecordingVerified = msg.PublisherVerified
	m.EnrichmentStatus = msg.Status
	if msg.Status != metadata.MatchAccepted {
		return m, nil
	}

	m.EnrichmentMatch = msg.Match
	m.RecordingLyricOffset = readRecordingLyricOffset(musicBrainzRecordingID(msg.Match.Track))
	if song, ok := m.loadLocalLyrics(); ok {
		m = m.cancelLyricsLookup()
		m.Song.Lyrics, m.Song.Timeline, m.LyricsState = song.Lyrics, song.Timeline, lyricsUser
		m.CurrentCue = 0
	}
	if id := musicBrainzRecordingID(msg.Match.Track); id != "" {
		for _, note := range loadReviewedNotes(id) {
			m.TrackContext = metadata.MergeTrackContext(m.TrackContext, metadata.TrackContext{Notes: []metadata.TrackNote{note}})
			m.addTrackPopup(note)
		}
		if note, err := loadPersonalDJNote(id); err == nil && note.Text != "" {
			m.PersonalTrackNote = note
			m.addTrackPopup(note)
		}
	}
	for _, story := range curatedDJStories(msg.Match.Track) {
		m.TrackContext = metadata.MergeTrackContext(m.TrackContext, metadata.TrackContext{Notes: []metadata.TrackNote{story}})
		m.addTrackPopup(story)
	}

	contextCmd := loadTrackContexts(
		m.ContextService,
		msg.TrackID,
		msg.Match.Track,
	)

	if m.CurrentStationID != "" && m.LyricsState != lyricsUser && m.LyricsState != lyricsRejected &&
		recordingLyricChoice(musicBrainzRecordingID(msg.Match.Track)) > 0 {
		duration := m.LyricsLookupDuration
		if duration <= 0 {
			duration = msg.Match.Duration
		}
		m, cmd := m.startLyricsLookup(msg.Match.Track.Artist, msg.Match.Track.Title, duration)
		return m, tea.Batch(contextCmd, cmd)
	}

	if msg.Match.Duration <= 0 || msg.Match.Duration == m.LyricsLookupDuration ||
		(m.CurrentStationID != "" && m.PlaybackItem.Duration > 0) {

		return m, contextCmd
	}

	if m.LyricsState == lyricsUser || m.LyricsState == lyricsLocal ||
		(m.LyricsState == lyricsRemote && !m.RadioLyricsProvisional) || m.LyricsState == lyricsJellyfin || m.LyricsState == lyricsRejected {

		return m, contextCmd
	}

	m, lyricsCmd := m.startLyricsLookup(msg.Match.Track.Artist, msg.Match.Track.Title, msg.Match.Duration)

	return m, tea.Batch(
		contextCmd,
		lyricsCmd,
	)

}
