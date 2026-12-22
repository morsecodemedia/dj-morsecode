package radio

import (
	"cmp"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

const StationHealthWarningThreshold = 5
const StationHealthCooldown = 30 * time.Minute

type StationHealthWarning struct {
	StationID   string
	Failures    int
	LastFailure time.Time
}

func (w StationHealthWarning) CoolingDown(now time.Time) bool {
	return !w.LastFailure.IsZero() && now.Before(w.LastFailure.Add(StationHealthCooldown))
}

// StationHealthWarnings derives warnings from tune outcomes in journal order.
// A confirmed tune clears the station's failure streak.
func StationHealthWarnings(outcomes []observation.StationObservation) []StationHealthWarning {
	streaks := make(map[string]StationHealthWarning)
	for _, event := range outcomes {
		if event.StationID == "" {
			continue
		}
		switch event.Kind {
		case observation.StationTuneConfirmed:
			delete(streaks, event.StationID)
		case observation.StationTuneFailed:
			streak := streaks[event.StationID]
			streak.StationID = event.StationID
			streak.Failures++
			streak.LastFailure = event.ObservedAt
			streaks[event.StationID] = streak
		}
	}

	var warnings []StationHealthWarning
	for _, streak := range streaks {
		if streak.Failures >= StationHealthWarningThreshold {
			warnings = append(warnings, streak)
		}
	}
	slices.SortFunc(warnings, func(a, b StationHealthWarning) int {
		if a.Failures != b.Failures {
			return cmp.Compare(b.Failures, a.Failures)
		}
		if !a.LastFailure.Equal(b.LastFailure) {
			return b.LastFailure.Compare(a.LastFailure)
		}
		return cmp.Compare(a.StationID, b.StationID)
	})
	return warnings
}
