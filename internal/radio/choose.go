package radio

type ChooseOptions struct {
	AllowCurrent bool
	RecentLimit  int
	Chooser      CandidateChooser
	ExcludeIDs   []string
}

func Choose(
	criteria Criteria,
	history History,
	options ChooseOptions,
) (Station, bool) {

	station, _, ok := ChooseWithRecency(criteria, history, options)
	return station, ok
}

// ChooseWithRecency also reports the recency window applied to the winning pool.
func ChooseWithRecency(criteria Criteria, history History, options ChooseOptions) (Station, int, bool) {

	candidates := Match(
		criteria,
	)

	candidates = excludeStations(
		candidates,
		options.ExcludeIDs,
	)

	if len(candidates) == 0 {
		return Station{}, 0, false
	}

	if !options.AllowCurrent {
		current, hasCurrent := history.Current()
		candidates = excludeCurrent(candidates, current, hasCurrent)
	}
	for recentLimit := options.RecentLimit; recentLimit >= 0; recentLimit-- {
		station, ok := SelectWithChooser(
			candidates,
			history,
			SelectionOptions{
				RecentLimit: recentLimit,
			},
			options.Chooser,
		)
		if ok {
			return station, recentLimit, true
		}

	}

	return Station{}, 0, false

}

func excludeCurrent(
	stations []Station,
	current Tune,
	hasCurrent bool,
) []Station {

	if !hasCurrent {
		return stations
	}

	var filtered []Station

	for _, station := range stations {

		if station.ID == current.StationID {
			continue
		}

		filtered = append(
			filtered,
			station,
		)

	}

	return filtered

}

func excludeStations(
	stations []Station,
	excludeIDs []string,
) []Station {

	if len(excludeIDs) == 0 {
		return stations
	}

	excluded := make(map[string]bool)

	for _, id := range excludeIDs {
		excluded[id] = true
	}

	var filtered []Station

	for _, station := range stations {

		if excluded[station.ID] {
			continue
		}

		filtered = append(
			filtered,
			station,
		)

	}

	return filtered

}
