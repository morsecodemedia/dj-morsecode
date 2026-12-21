package radio

import (
	"slices"
	"strings"
)

// ChooseSideways makes a one-station detour within one energy point of the
// current station. The caller retains its programmed listening intent.
func ChooseSideways(current Station, history History, options ChooseOptions) (Station, bool) {
	if current.Genre == "" || current.Energy == 0 {
		return Station{}, false
	}
	var candidates []Station
	for _, station := range Stations {
		if station.ID == current.ID || station.Genre == "" || strings.EqualFold(station.Genre, current.Genre) ||
			station.Energy == 0 || station.Energy < current.Energy-1 || station.Energy > current.Energy+1 ||
			slices.Contains(options.ExcludeIDs, station.ID) {
			continue
		}
		candidates = append(candidates, station)
	}
	for limit := options.RecentLimit; limit >= 0; limit-- {
		if station, ok := SelectWithChooser(candidates, history, SelectionOptions{RecentLimit: limit}, options.Chooser); ok {
			return station, true
		}
	}
	return Station{}, false
}
