package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestConstrainedRotationCandidates(t *testing.T) {
	old := radio.Stations
	radio.Stations = []radio.Station{
		{ID: "a", Genre: "Jazz", Tags: []string{"roots"}},
		{ID: "b", Genre: "Jazz"},
		{ID: "c", Genre: "Rock", Tags: []string{"indie"}},
	}
	t.Cleanup(func() { radio.Stations = old })
	now := time.Now()
	history := []radio.Tune{{StationID: "a", TunedAt: now.Add(-2 * time.Minute)}, {StationID: "a", TunedAt: now.Add(-time.Minute)}}
	candidates := []radio.Station{radio.Stations[0], radio.Stations[1], radio.Stations[2]}
	got := constrainedRotationCandidates(candidates, history, stationRotationConstraints{Enabled: true, MaxConsecutiveVisits: 2, MinimumRelatedSeparation: 1})
	if !reflect.DeepEqual(got, []radio.Station{radio.Stations[2]}) {
		t.Fatalf("filtered candidates = %+v", got)
	}
	// If all candidates violate a rule, preserve the eligible set rather than deadlock.
	allRelated := constrainedRotationCandidates(candidates[:2], history, stationRotationConstraints{Enabled: true, MinimumRelatedSeparation: 1})
	if len(allRelated) != 2 {
		t.Fatalf("constraints removed every candidate: %+v", allRelated)
	}
	if err := (stationRotationConstraints{Enabled: true, MaxConsecutiveVisits: -1}).validate(); err == nil {
		t.Fatal("negative limit accepted")
	}
}
