package radio

import (
	"testing"
	"time"
)

func TestTakeMeSideways(t *testing.T) {
	original := Stations
	defer func() { Stations = original }()
	current := Station{ID: "current", Genre: "Jazz", Energy: 2}
	recent := Station{ID: "recent", Genre: "Folk", Energy: 3}
	target := Station{ID: "target", Genre: "Soul", Energy: 2}
	Stations = []Station{current, recent, target,
		{ID: "same", Genre: "jazz", Energy: 2}, {ID: "too-intense", Genre: "Rock", Energy: 4}}
	var history History
	history.Add(recent.ID, time.Now())
	history.Add(current.ID, time.Now())
	station, ok := ChooseSideways(current, history, ChooseOptions{RecentLimit: 2})
	if !ok || station.ID != target.ID {
		t.Fatalf("want %s, got %+v", target.ID, station)
	}
	station, ok = ChooseSideways(current, history, ChooseOptions{RecentLimit: 2, ExcludeIDs: []string{target.ID, recent.ID}})
	if ok {
		t.Fatalf("selected ineligible station %+v", station)
	}
}
