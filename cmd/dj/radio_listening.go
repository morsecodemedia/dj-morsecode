package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func (m *model) resetRadioListening() {
	m.RadioListening = observation.RadioListening{}
	m.ConfirmedRadioID = ""
	m.ConfirmedRadioPath = ""
}

func (m *model) sampleRadioListening(snapshot playbackSnapshot, metadataObserved bool) {
	if m.ObservationHistory == nil {
		return
	}
	if snapshot.Path != "" && snapshot.Path != m.ConfirmedRadioPath {
		m.resetRadioListening()
	}
	if m.ConfirmedRadioID == "" || snapshot.Path == "" || !metadataObserved {
		m.RadioListening.Interrupt()
		return
	}
	item := m.PlaybackItem
	audible := item.HasTrackIdentity() && !snapshot.IsIdle && m.Player.Audible()
	if event, ok := m.RadioListening.Sample(m.ConfirmedRadioID, item, audible, time.Now()); ok {
		_ = m.ObservationHistory.RecordRadioListen(event)
	}
}
