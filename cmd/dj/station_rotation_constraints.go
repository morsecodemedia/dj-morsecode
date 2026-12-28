package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

// stationRotationConstraints is opt-in; zero values preserve current behavior.
type stationRotationConstraints struct {
	Enabled                  bool `json:"enabled,omitempty"`
	MaxConsecutiveVisits     int  `json:"max_consecutive_visits,omitempty"`
	MinimumRelatedSeparation int  `json:"minimum_related_separation,omitempty"`
}

func (c stationRotationConstraints) validate() error {
	if c.MaxConsecutiveVisits < 0 || c.MinimumRelatedSeparation < 0 {
		return fmt.Errorf("rotation limits cannot be negative")
	}
	if c.MaxConsecutiveVisits > 100 || c.MinimumRelatedSeparation > 100 {
		return fmt.Errorf("rotation limits cannot exceed 100")
	}
	return nil
}

// constrainedRotationCandidates filters candidates against confirmed history.
// It relaxes each constraint independently when that filter would remove every
// otherwise eligible choice. Relatedness uses exact explicit Genre and Tags.
func constrainedRotationCandidates(candidates []radio.Station, history []radio.Tune, config stationRotationConstraints) []radio.Station {
	if !config.Enabled || len(candidates) == 0 || config.validate() != nil {
		return slices.Clone(candidates)
	}
	result := slices.Clone(candidates)
	if limit := config.MaxConsecutiveVisits; limit > 0 {
		consecutive := 0
		for i := len(history) - 1; i >= 0 && history[i].StationID == history[len(history)-1].StationID; i-- {
			consecutive++
		}
		if consecutive >= limit {
			latest := history[len(history)-1].StationID
			filtered := slices.DeleteFunc(slices.Clone(result), func(s radio.Station) bool { return s.ID == latest })
			if len(filtered) > 0 {
				result = filtered
			}
		}
	}
	if distance := config.MinimumRelatedSeparation; distance > 0 && len(history) > 0 {
		recent := make([]radio.Station, 0, min(distance, len(history)))
		for _, tune := range history[max(0, len(history)-distance):] {
			if prior, ok := radio.Find(tune.StationID); ok {
				recent = append(recent, *prior)
			}
		}
		filtered := slices.DeleteFunc(slices.Clone(result), func(candidate radio.Station) bool {
			for _, prior := range recent {
				if rotationRelated(candidate, prior) {
					return true
				}
			}
			return false
		})
		if len(filtered) > 0 {
			result = filtered
		}
	}
	return result
}

func rotationRelated(a, b radio.Station) bool {
	if a.ID == b.ID {
		return true
	}
	if x, y := strings.TrimSpace(a.Genre), strings.TrimSpace(b.Genre); x != "" && strings.EqualFold(x, y) {
		return true
	}
	for _, tag := range a.Tags {
		if strings.TrimSpace(tag) != "" && slices.ContainsFunc(b.Tags, func(other string) bool { return strings.EqualFold(strings.TrimSpace(tag), strings.TrimSpace(other)) }) {
			return true
		}
	}
	return false
}
