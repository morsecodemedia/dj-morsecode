package observation

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

const meaningfulRadioListen = 30 * time.Second

// The application polls once a second. Discard longer gaps rather than
// inferring playback across a stall or a suspended process.
const maxRadioSampleGap = 2 * time.Second

type RadioTrackListen struct {
	RecordingID string `json:",omitempty"`
	SessionID   string `json:",omitempty"`
	StationID   string
	Artist      string
	Title       string
	PlayedAt    time.Time
}

type RadioListening struct {
	stationID string
	track     metadata.PlaybackItem
	last      time.Time
	started   time.Time
	heard     time.Duration
	saved     bool
}

// Interrupt discards the interval around a pause, mute or missing sample.
func (l *RadioListening) Interrupt() {
	l.last = time.Time{}
}

func (l *RadioListening) Sample(
	stationID string,
	item metadata.PlaybackItem,
	audible bool,
	now time.Time,
) (RadioTrackListen, bool) {
	if stationID != l.stationID {
		*l = RadioListening{stationID: stationID}
	}

	switch item.Type {
	case metadata.PlaybackAdvertisement, metadata.PlaybackStationID, metadata.PlaybackProgram:
		*l = RadioListening{stationID: stationID}
		return RadioTrackListen{}, false
	}

	if stationID == "" || !item.HasTrackIdentity() {
		l.Interrupt()
		return RadioTrackListen{}, false
	}

	if !l.track.SameTrackIdentity(item) {
		*l = RadioListening{stationID: stationID}
	}
	l.track = item

	if !audible {
		l.Interrupt()
		return RadioTrackListen{}, false
	}
	if l.saved {
		return RadioTrackListen{}, false
	}

	previous := l.last
	l.last = now
	elapsed := now.Sub(previous)
	if previous.IsZero() || elapsed <= 0 || elapsed > maxRadioSampleGap {
		return RadioTrackListen{}, false
	}
	if l.started.IsZero() {
		l.started = previous
	}
	l.heard += elapsed
	if l.heard < meaningfulRadioListen {
		return RadioTrackListen{}, false
	}

	l.saved = true
	return RadioTrackListen{
		StationID: stationID,
		Artist:    item.Artist,
		Title:     item.Title,
		PlayedAt:  l.started,
	}, true
}
