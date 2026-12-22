package radio

import (
	"testing"
	"time"
)

func TestChooseIntensityPreservesSessionCriteria(t *testing.T) {
	original := Stations
	t.Cleanup(func() { Stations = original })
	current := Station{ID: "current", Genre: "Jazz", Energy: 3, Contexts: []string{"focus"}}
	Stations = []Station{
		current,
		{ID: "rock", Genre: "Rock", Energy: 2, Contexts: []string{"focus"}},
		{ID: "party", Genre: "Jazz", Energy: 4, Contexts: []string{"party"}},
		{ID: "failed", Genre: "Jazz", Energy: 2, Contexts: []string{"focus"}},
		{ID: "quiet", Genre: "Jazz", Energy: 1, Contexts: []string{"focus"}},
		{ID: "recent", Genre: "Jazz", Energy: 4, Contexts: []string{"focus"}},
		{ID: "louder", Genre: "Jazz", Energy: 4, Contexts: []string{"focus"}},
		{ID: "intense", Genre: "Jazz", Energy: 5, Contexts: []string{"focus"}},
		{ID: "unrated", Genre: "Jazz", Contexts: []string{"focus"}},
	}
	var history History
	history.Add("recent", time.Unix(1, 0))
	history.Add(current.ID, time.Unix(2, 0))
	criteria := Criteria{Genres: []string{"Jazz"}, Contexts: []string{"focus"}, MinEnergy: 3, MaxEnergy: 3}
	options := ChooseOptions{RecentLimit: 3, ExcludeIDs: []string{"failed"}}

	for _, tc := range []struct {
		direction EnergyDirection
		want      string
	}{
		{LowerEnergy, "quiet"},
		{HigherEnergy, "louder"},
	} {
		station, ok := ChooseIntensity(current, criteria, tc.direction, history, options)
		if !ok || station.ID != tc.want {
			t.Errorf("direction %d: got %q, want %q", tc.direction, station.ID, tc.want)
		}
	}
}

func TestChooseIntensityRequiresRatedStationsAndRoomToShift(t *testing.T) {
	for _, tc := range []struct {
		energy    int
		direction EnergyDirection
	}{
		{0, HigherEnergy},
		{1, LowerEnergy},
		{5, HigherEnergy},
	} {
		if station, ok := ChooseIntensity(Station{Energy: tc.energy}, Criteria{}, tc.direction, History{}, ChooseOptions{}); ok {
			t.Errorf("energy %d, direction %d: unexpected station %q", tc.energy, tc.direction, station.ID)
		}
	}
}
