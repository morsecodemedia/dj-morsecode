package main

import (
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func BenchmarkRecordingHistoryReport(b *testing.B) {
	now := time.Now()
	listens := make([]observation.RadioTrackListen, 10000)
	for i := range listens {
		listens[i] = observation.RadioTrackListen{PlayedAt: now.Add(-time.Duration(i) * time.Minute),
			RecordingID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i%1500), Artist: fmt.Sprintf("Artist %d", i%250), Title: fmt.Sprintf("Title %d", i%1500)}
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := reportQualifiedRecordings(listens, now, 30*24*time.Hour, io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStationRotationConstraints(b *testing.B) {
	candidates := make([]radio.Station, 1500)
	for i := range candidates {
		candidates[i] = radio.Station{ID: fmt.Sprint(i), Genre: fmt.Sprintf("Genre %d", i%15)}
	}
	original := radio.Stations
	radio.Stations = candidates
	b.Cleanup(func() { radio.Stations = original })
	history := []radio.Tune{{StationID: "1498"}, {StationID: "1499"}, {StationID: "1499"}}
	configuration := stationRotationConstraints{Enabled: true, MaxConsecutiveVisits: 2, MinimumRelatedSeparation: 2}
	b.ReportAllocs()
	for b.Loop() {
		_ = constrainedRotationCandidates(candidates, history, configuration)
	}
}

func TestRecordingCopyPreferencePromotesConfiguredLibrary(t *testing.T) {
	t.Setenv("DJ_MORSECODE_RECORDING_COPY_ORDER", "navidrome:archive,local")
	rows := []discoveryRow{
		{Media: source.MediaItem{Kind: source.MediaTrack, Artist: "Artist", Title: "Track", Album: "Album", Ref: source.ItemRef{Source: source.Source{Kind: source.KindLocal}}}},
		{Media: source.MediaItem{Kind: source.MediaTrack, Artist: "Artist", Title: "Track", Album: "Album", Ref: source.ItemRef{Source: source.Source{Kind: source.KindNavidrome, ID: "archive"}}}},
	}
	grouped, removed := discoveryRowsWithCopies(rows)
	if removed != 1 || len(grouped) != 1 || grouped[0].Media.Ref.Source.ID != "archive" || grouped[0].Copies[0].Media.Ref.Source.Kind != source.KindLocal {
		t.Fatalf("grouped=%+v removed=%d", grouped, removed)
	}
}
