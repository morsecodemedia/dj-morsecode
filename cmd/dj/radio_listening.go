package main

import (
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func (m *model) resetRadioListening() {
	m.RadioListening = observation.RadioListening{}
	m.ConfirmedRadioID = ""
}

func (m *model) sampleRadioListening(snapshot playbackSnapshot, metadataObserved bool) {
	if m.ObservationHistory == nil {
		return
	}
	if m.ConfirmedRadioID == "" || snapshot.Path == "" || !metadataObserved {
		m.RadioListening.Interrupt()
		return
	}
	item := m.PlaybackItem
	audible := snapshot.Audible
	if event, ok := m.RadioListening.Sample(m.ConfirmedRadioID, item, audible, time.Now()); ok {
		if m.EnrichmentStatus == metadata.MatchAccepted && m.LastTrack != "" &&
			m.EnrichmentMatch.Track.Artist != "" && m.EnrichmentMatch.Track.Title != "" &&
			strings.EqualFold(m.Song.Artist, event.Artist) && strings.EqualFold(m.Song.Title, event.Title) {
			for _, id := range m.EnrichmentMatch.Track.Identifiers {
				if id.Scheme == metadata.IdentifierMusicBrainz {
					event.RecordingID = id.Value
					break
				}
			}
		}
		_ = m.ObservationHistory.RecordRadioListen(event)
	}
}
