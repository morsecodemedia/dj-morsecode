package radio

import (
	"slices"
	"strings"
)

type Criteria struct {
	StationIDs []string `json:",omitempty"`
	Genres     []string
	Tags       []string
	Moods      []string
	Contexts   []string

	MinEnergy int
	MaxEnergy int
}

func Match(criteria Criteria) []Station {

	var matches []Station

	for _, station := range Stations {
		if criteria.Matches(station) {
			matches = append(matches, station)
		}
	}
	return matches
}

func (criteria Criteria) Matches(station Station) bool {
	if criteria.StationIDs != nil && !slices.Contains(criteria.StationIDs, station.ID) && !slices.ContainsFunc(station.Aliases, func(alias string) bool { return slices.Contains(criteria.StationIDs, alias) }) {
		return false
	}
	musicSession := len(criteria.Moods) > 0 || len(criteria.Contexts) > 0 || criteria.MinEnergy > 0 || criteria.MaxEnergy > 0
	if musicSession && len(criteria.Genres) == 0 && len(criteria.Tags) == 0 && station.SpokenWord() {
		return false
	}
	return matchesAny([]string{station.Genre}, criteria.Genres) &&
		matchesAny(station.Tags, criteria.Tags) &&
		matchesAny(station.Moods, criteria.Moods) &&
		matchesAny(station.Contexts, criteria.Contexts) &&
		(criteria.MinEnergy <= 0 || station.Energy >= criteria.MinEnergy) &&
		(criteria.MaxEnergy <= 0 || station.Energy <= criteria.MaxEnergy)
}

func matchesAny(
	values []string,
	wanted []string,
) bool {

	if len(wanted) == 0 {
		return true
	}

	for _, candidate := range values {

		for _, target := range wanted {

			if strings.EqualFold(
				candidate,
				target,
			) {
				return true
			}

		}

	}

	return false

}
