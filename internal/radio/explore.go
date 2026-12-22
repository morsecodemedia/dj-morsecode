package radio

import (
	"slices"
	"strings"
	"time"
)

type Exploration int

const (
	Encore Exploration = iota
	Surprise
	Deeper
)

type StationListening struct {
	Tunes int
	Last  time.Time
}

// Explore chooses a single detour. The caller keeps the original session intent.
func Explore(kind Exploration, current Station, criteria Criteria, history History, options ChooseOptions, listening map[string]StationListening) (Station, bool) {
	if current.Energy < 1 || current.Energy > 5 {
		return Station{}, false
	}
	if kind == Encore || kind == Deeper {
		if current.Genre == "" {
			return Station{}, false
		}
		criteria.Genres = nil
	}
	criteria.MinEnergy = max(1, criteria.MinEnergy, current.Energy-1)
	if criteria.MaxEnergy == 0 {
		criteria.MaxEnergy = 5
	}
	criteria.MaxEnergy = min(criteria.MaxEnergy, current.Energy+1)
	candidates := slices.DeleteFunc(Match(criteria), func(station Station) bool {
		if station.ID == current.ID || slices.Contains(options.ExcludeIDs, station.ID) {
			return true
		}
		sameGenre := strings.EqualFold(station.Genre, current.Genre)
		switch kind {
		case Encore:
			return !sameGenre
		case Deeper:
			return !sameGenre && sharedTags(current, station) == 0
		}
		return false
	})
	rank := func(station Station) int {
		switch kind {
		case Encore:
			return -sharedTags(current, station)
		case Deeper:
			return listening[station.ID].Tunes
		}
		return 0
	}
	better := func(a, b Station) bool {
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		if kind == Deeper && sharedTags(current, a) != sharedTags(current, b) {
			return sharedTags(current, a) > sharedTags(current, b)
		}
		if kind != Encore {
			return listening[a.ID].Last.Before(listening[b.ID].Last)
		}
		return false
	}
	chooser := func(eligible []Station) (Station, bool) {
		best := eligible[0]
		for _, station := range eligible[1:] {
			if better(station, best) {
				best = station
			}
		}
		var tied []Station
		for _, station := range eligible {
			if !better(best, station) {
				tied = append(tied, station)
			}
		}
		if options.Chooser != nil {
			return options.Chooser(tied)
		}
		return best, true
	}
	for limit := options.RecentLimit; limit >= 0; limit-- {
		if station, ok := SelectWithChooser(candidates, history, SelectionOptions{RecentLimit: limit}, chooser); ok {
			return station, true
		}
	}
	return Station{}, false
}

func sharedTags(a, b Station) int {
	count := 0
	for _, tag := range a.Tags {
		if matchesAny(b.Tags, []string{tag}) {
			count++
		}
	}
	return count
}
