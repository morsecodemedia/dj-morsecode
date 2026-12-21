package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

const (
	djNoteDuration = 8 * time.Second
	djNoteCooldown = 30 * time.Minute
)

func (m *model) noteStationReturn(stationID string, now time.Time) {
	if m.ObservationHistory == nil || (!m.LastDJNote.IsZero() && now.Sub(m.LastDJNote) < djNoteCooldown) {
		return
	}
	outcomes := m.ObservationHistory.StationOutcomes()
	for i := len(outcomes) - 1; i >= 0; i-- {
		event := outcomes[i]
		if event.StationID != stationID || event.Kind != observation.StationTuneConfirmed {
			continue
		}
		days := int(now.Sub(event.ObservedAt) / (24 * time.Hour))
		if days >= 7 {
			m.DJNote = fmt.Sprintf("Last heard this station %d days ago.", days)
			m.LastDJNote = now
		}
		return
	}
}
