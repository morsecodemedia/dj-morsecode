package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

type radioLyricClock struct {
	track, endpoint, anchorSource, calibrationSource string
	backupMismatch                                   bool
	publisherCompared                                bool
	publisherGap                                     time.Duration
	lostAnchor, recoveryAttempted                    bool
	root, entry                                      int64
	sample, calibrationChecked                       time.Time
	position, elapsed, correction                    time.Duration
	playing, anchored, calibrated, publisherAnchor   bool
}

func radioLyricCorrection(station string) (time.Duration, bool) {
	offset, configured, _ := readRadioLyricCorrection(station)
	return offset, configured
}

func readRadioLyricCorrection(station string) (time.Duration, bool, error) {
	path, err := appConfigPath(radioLyricOffsetsFile)
	if err != nil {
		return 0, false, err
	}
	offsets, err := readOptionalJSON[map[string]int64](path)
	if err != nil {
		return 0, false, err
	}
	ms, configured := offsets[station]
	return time.Duration(min(maxRadioLyricOffsetMS, max(-maxRadioLyricOffsetMS, ms))) * time.Millisecond, configured, nil
}

func (c *radioLyricClock) refreshCalibration(station string, now time.Time) {
	if !c.calibrationChecked.IsZero() && now.Sub(c.calibrationChecked) < 3*time.Second {
		return
	}
	c.calibrationChecked = now
	offset, calibrated, err := readRadioLyricCorrection(station)
	if err != nil {
		return
	}
	source := "uncalibrated"
	if calibrated {
		source = "station fallback"
	}
	if c.endpoint != "" {
		if path, err := appConfigPath(radioEndpointOffsetsFile); err == nil {
			endpoints, err := readOptionalJSON[map[string]int64](path)
			if err != nil {
				return
			}
			if ms, ok := endpoints[c.endpoint]; ok {
				source = "endpoint override"
				offset, calibrated = time.Duration(min(maxRadioLyricOffsetMS, max(-maxRadioLyricOffsetMS, ms)))*time.Millisecond, true
			}
		}
	}
	if c.publisherAnchor && !calibrated {
		c.anchored, c.publisherAnchor, c.anchorSource = false, false, ""
	}
	c.correction, c.calibrated, c.calibrationSource = offset, calibrated, source
}
func (m model) updateRadioLyricClock(snapshot playbackSnapshot, resolved playbackTrack, previous metadata.PlaybackItem, now time.Time) model {
	clock := &m.RadioLyricsClock
	if snapshot.RootID != clock.root || snapshot.EntryID != clock.entry || clock.track != resolved.TrackID {
		boundary := clock.root == snapshot.RootID && clock.entry == snapshot.EntryID &&
			clock.track != "" && resolved.Observed && previous.HasTrackIdentity() &&
			m.PlaybackItem.HasTrackIdentity() && !previous.SameTrackIdentity(m.PlaybackItem) &&
			!clock.sample.IsZero() && now.Sub(clock.sample) <= 3*TickRate && clock.playing &&
			snapshot.Valid && !snapshot.IsIdle && !snapshot.Paused
		*clock = radioLyricClock{track: resolved.TrackID, endpoint: radioEndpointKey(m.CurrentStationID, m.StationEndpoint), root: snapshot.RootID, entry: snapshot.EntryID, anchored: boundary}
		if boundary {
			clock.anchorSource = "observed track change"
		}
	}
	if clock.calibrationChecked.IsZero() || now.Sub(clock.calibrationChecked) >= 3*time.Second {
		if station, ok := m.CurrentStation(); ok {
			clock.backupMismatch = endpointBackupEvidence(*station, m.StationEndpoint).blocksTiming(now)
			if clock.backupMismatch && clock.publisherAnchor {
				clock.publisherAnchor, clock.anchored, clock.anchorSource = false, false, ""
			}
		}
	}
	clock.refreshCalibration(m.CurrentStationID, now)
	clock.samplePlayback(snapshot, now)
	return m
}

func (c *radioLyricClock) samplePlayback(snapshot playbackSnapshot, now time.Time) {
	if !snapshot.Valid || snapshot.RootID == 0 || snapshot.RootID != c.root || snapshot.EntryID != c.entry {
		// Keep the last valid sample across a brief IPC failure. A long
		// gap or a position discontinuity invalidates the anchor on return.
		return
	}
	playing := !snapshot.IsIdle && !snapshot.Paused
	if c.anchored && playing && c.playing {
		wall := now.Sub(c.sample)
		delta := snapshot.Position - c.position
		switch {
		case wall <= 0:
		case c.position > 0 && snapshot.Position > 0 && delta >= 0 && delta <= wall+2*time.Second && wall <= 3*TickRate:
			c.elapsed += delta
		case c.position == 0 && snapshot.Position >= 0 && wall <= 3*TickRate:
			c.elapsed += wall
		default:
			c.anchored, c.lostAnchor, c.anchorSource = false, true, ""
		}
	} else if c.anchored && playing && !c.playing && c.position > 0 && snapshot.Position > 0 &&
		(snapshot.Position-c.position).Abs() > 2*time.Second {
		c.anchored, c.lostAnchor, c.anchorSource = false, true, ""
	}
	// Preserve the last known playing position across pauses and buffering.
	// mpv can temporarily report zero or the seek destination while idle.
	if playing || c.sample.IsZero() {
		c.position = snapshot.Position
	}
	c.sample, c.playing = now, playing
}

func (m model) playbackLyricsSong() music.Song {
	song := m.Song
	if m.CurrentStationID != "" && (m.RadioLyricsLiveVersion || m.RadioLyricsClock.backupMismatch || !m.RadioLyricsClock.anchored || m.RadioLyricsClock.track != m.LastTrack) {
		song.Timeline = nil
	}
	return song
}
