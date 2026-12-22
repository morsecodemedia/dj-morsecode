package radio

import (
	"testing"
	"time"
)

func TestExploreChoosesDifferentKindsOfDetours(t *testing.T) {
	prior := Stations
	t.Cleanup(func() { Stations = prior })
	current := Station{ID: "current", Genre: "Jazz", Tags: []string{"instrumental"}, Energy: 3}
	Stations = []Station{
		current,
		{ID: "encore", Genre: "Jazz", Tags: []string{"instrumental"}, Energy: 3, Moods: []string{"calm"}},
		{ID: "deep", Genre: "Soul", Tags: []string{"instrumental"}, Energy: 3, Moods: []string{"calm"}},
		{ID: "surprise", Genre: "Rock", Energy: 3, Moods: []string{"calm"}},
		{ID: "hidden", Genre: "Jazz", Tags: []string{"instrumental"}, Energy: 3, Moods: []string{"calm"}},
	}
	listening := map[string]StationListening{
		"encore": {Tunes: 4, Last: time.Unix(20, 0)},
		"deep":   {Tunes: 1, Last: time.Unix(10, 0)},
	}
	for _, tc := range []struct {
		action Exploration
		id     string
	}{{Encore, "encore"}, {Surprise, "surprise"}, {Deeper, "deep"}} {
		selected, ok := Explore(tc.action, current, Criteria{Moods: []string{"calm"}}, History{}, ChooseOptions{ExcludeIDs: []string{"hidden"}}, listening)
		if !ok || selected.ID != tc.id {
			t.Errorf("action %v: got %q, want %q", tc.action, selected.ID, tc.id)
		}
	}
}
