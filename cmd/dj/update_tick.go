package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type playbackSampleMsg struct {
	Generation uint64
	Snapshot   playbackSnapshot
}

func (m model) samplePlayback() tea.Cmd {
	generation, playback := m.PlaybackGeneration, m.Player
	return func() tea.Msg { return playbackSampleMsg{Generation: generation, Snapshot: snapshotPlayback(playback)} }
}

func (m model) updatePlaybackSample(msg playbackSampleMsg) (tea.Model, tea.Cmd) {
	next, cmd := m.applyPlaybackSample(msg)
	if m.RadioLyricTrace != nil {
		if after, ok := next.(model); ok {
			m.RadioLyricTrace.transition(m, after, time.Now())
		}
	}
	return next, cmd
}

func (m model) applyPlaybackSample(msg playbackSampleMsg) (tea.Model, tea.Cmd) {
	if msg.Generation != m.PlaybackGeneration {
		return m, tick()
	}

	now := time.Now()
	if now.Sub(m.LastDJNote) >= djNoteDuration {
		m.DJNote = ""
	}
	snapshot := msg.Snapshot
	m.LastPlayback = snapshot
	if next, moved := m.syncQueueOwner(snapshot, now); moved {
		return next, tick()
	} else {
		m = next
	}
	m.advanceTrackPopups(snapshot, now)
	m.measureListeningTime(snapshot, now)
	if next, stopped := m.checkSleepTimer(snapshot, now); stopped {
		return next, tick()
	} else {
		m = next
	}
	var setChanged bool
	m, setChanged = m.advanceDJSet(now)
	if setChanged {
		return m, tick()
	}
	m, attributed := m.reconcilePlayback(snapshot, now)
	m = m.saveDJSetProgress(now, false)
	if !attributed {
		if m.CurrentStationID != "" {
			m.RadioLyricsClock.samplePlayback(snapshot, now)
		}
		return m, tick()
	}
	snapshot.IsRadio = m.CurrentStationID != ""
	if m.SourceMedia.Valid() && snapshot.Position >= 15*time.Second {
		m.MediaProgressStarted = true
	}
	if m.ExcerptRoot != 0 && m.ExcerptRoot == snapshot.RootID && snapshot.Position >= m.ExcerptEnd {
		if m.Player != nil {
			if err := m.Player.SetPaused(true); err == nil {
				m.ExcerptRoot, m.ExcerptEnd = 0, 0
				m.PlaybackStatus = "Excerpt finished."
			}
		}
		return m, tick()
	}
	m = m.maybeSkipSpokenOutro(snapshot)
	m = m.checkpointMedia(snapshot, now, false)
	if isSpokenWord(m.SourceMedia) {
		m.NowPlaying = m.SourceMedia.Title
		if m.NowPlaying == "" {
			m.NowPlaying = m.SourceMedia.Ref.Name
		}
		m.Song.Title = m.NowPlaying
		m.Song.Artist = m.SourceMedia.Artist
		m.Song.Duration = snapshot.Duration
		m.OnAir = !snapshot.Paused
		return m, tick()
	}
	if snapshot.Duration > 0 {
		m.Song.Duration = snapshot.Duration
	}
	m, snapshot = m.guardRadioMetadata(snapshot, now)
	previous := m.PlaybackItem
	m, resolved := m.resolvePlaybackTrack(snapshot)
	if snapshot.IsRadio {
		m = m.updateRadioLyricClock(snapshot, resolved, previous, now).captureRadioCalibration(now)
		if resolved.Observed {
			m.observePlayback(m.PlaybackItem, m.CurrentStationID, resolved.TrackID)
		}
	}
	m.sampleRadioListening(snapshot, resolved.Observed)
	position := m.lyricPlaybackPosition()
	next, rotated := m.scheduledStationRotation(now, snapshot, previous, resolved.Observed)
	if rotated {
		return next, tick()
	}
	m = next

	track := resolved.Track

	if snapshot.IsRadio &&
		resolved.Observed &&
		!m.PlaybackItem.IsTrack() {

		m = m.clearTrackState()
		if show := m.PlaybackItem; show.Type == metadata.PlaybackProgram {
			if station, ok := m.CurrentStation(); ok && station.SpokenWord() {
				m.NowPlaying, m.Song.Title, m.Song.Artist = show.Title, show.Title, show.Artist
				m.OnAir = !snapshot.Paused
			}
		}
		return m, tick()
	}

	if track.RawTitle == "" {
		return m, tick()
	}

	if track.Valid {

		if snapshot.IsRadio {

			m.NowPlaying =
				m.PlaybackItem.DisplayTitle()

		} else if m.SourceMedia.Ref.Source.Kind == source.KindLocal {
			m.NowPlaying = track.Title
			if track.Artist != "" {
				m.NowPlaying = track.Artist + " - " + track.Title
			}
		} else if m.SourceMedia.Valid() &&
			m.SourceMedia.Ref.Name != "" {

			m.NowPlaying =
				m.SourceMedia.Ref.Name

		} else {

			m.NowPlaying =
				track.RawTitle

		}

		if resolved.TrackID != m.LastTrack {

			return m.startTrack(
				resolved,
				snapshot.IsRadio,
			)

		}

		if snapshot.IsRadio && m.Song.Album == "" && resolved.Album != "" &&
			(m.LyricsState == lyricsSearching || m.LyricsState == lyricsUnavailable || m.RadioLyricsProvisional) {
			m.Song.Album = resolved.Album
			m, lyricsCmd := m.startLyricsLookup(track.Artist, track.Title, max(resolved.Duration, m.LyricsLookupDuration))
			return m, tea.Batch(tick(), lyricsCmd)
		}

		if snapshot.IsRadio && resolved.Duration > 0 && resolved.Duration != m.LyricsLookupDuration &&
			(m.LyricsState == lyricsSearching || m.LyricsState == lyricsUnavailable || m.RadioLyricsProvisional) {
			m, lyricsCmd := m.startLyricsLookup(track.Artist, track.Title, resolved.Duration)
			return m, tea.Batch(tick(), lyricsCmd)
		}

		if !snapshot.IsRadio &&
			resolved.Duration > 0 &&
			m.LyricsLookupDuration <= 0 &&
			m.LyricsState == lyricsSearching {

			m, lyricsCmd := m.startLyricsLookup(track.Artist, track.Title, resolved.Duration)
			return m, tea.Batch(tick(), lyricsCmd)

		}

	}

	m.CurrentCue = player.CurrentCue(
		m.Song.Timeline,
		position,
	)

	if snapshot.Valid && !snapshot.Paused && !snapshot.IsIdle {
		m = m.observeTimedLyricDisplay(now)
	}
	m.OnAir = !m.OnAir
	if snapshot.IsRadio && m.RadioLyricsClock.lostAnchor && !m.RadioLyricsClock.recoveryAttempted && m.RadioLyricsClock.calibrated && m.RadioLyricsClock.playing {
		next, cmd := m.lookupRadioPublisherLyrics()
		if cmd != nil {
			next.RadioLyricsClock.recoveryAttempted = true
			return next, tea.Batch(tick(), cmd)
		}
	}
	return m, tick()
}
