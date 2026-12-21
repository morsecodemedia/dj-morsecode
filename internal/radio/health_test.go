package radio

import (
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func TestStationHealthWarnings(t *testing.T) {
	var outcomes []observation.StationObservation
	at := time.Unix(100, 0)
	record := func(id string, kind observation.StationKind) {
		at = at.Add(time.Second)
		outcomes = append(outcomes, observation.StationObservation{StationID: id, Kind: kind, ObservedAt: at})
	}

	for range StationHealthWarningThreshold - 1 {
		record("under-threshold", observation.StationTuneRequested)
		record("under-threshold", observation.StationTuneFailed)
	}
	record("under-threshold", observation.StationTuneRequested)

	for range StationHealthWarningThreshold {
		record("recovered", observation.StationTuneFailed)
		record("first", observation.StationTuneFailed)
		record("second", observation.StationTuneFailed)
	}
	record("recovered", observation.StationTuneConfirmed)
	record("recovered", observation.StationTuneFailed)
	record("first", observation.StationTuneFailed)
	lastFailure := at
	record("first", observation.StationTuneRequested)

	warnings := StationHealthWarnings(outcomes)
	if len(warnings) != 2 || warnings[0].StationID != "first" ||
		warnings[0].Failures != 6 || !warnings[0].LastFailure.Equal(lastFailure) ||
		warnings[1].StationID != "second" || warnings[1].Failures != 5 {
		t.Fatalf("unexpected station health warnings: %+v", warnings)
	}
}
