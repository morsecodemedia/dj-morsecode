package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestTheCurrentBuiltInStationUsesPublisherEvidence(t *testing.T) {
	catalog, err := radio.LoadBuiltinCatalog(filepath.Join(t.TempDir(), "stations.json"))
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	index := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == "the-current" })
	if index < 0 {
		t.Fatal("The Current is missing from the built-in catalog")
	}
	station := stations[index]
	if err := radio.ValidateStation(station); err != nil {
		t.Fatal(err)
	}
	if guideScheduleURL(station) != theCurrentScheduleURL {
		t.Fatalf("unexpected schedule source: %q", guideScheduleURL(station))
	}
	for _, endpoint := range station.Endpoints(radio.StreamPreference{}) {
		if _, _, read := radioPublisherAdapter(station, endpoint); read == nil {
			t.Fatalf("%s has no publisher timing adapter", endpoint)
		}
	}
}

func TestTheCurrentScheduleAndRadioEvidence(t *testing.T) {
	at := time.Date(2027, 1, 1, 10, 1, 0, 0, time.FixedZone("CST", -6*3600))
	program := map[string]any{"showName": "Synthetic show", "hostName": "Fixture host", "id": 17,
		"startTime": at.Add(-time.Minute), "endTime": at.Add(time.Hour)}
	track := map[string]any{"song_type": "PopularSong", "artist": "Fixture artist", "title": "Fixture song",
		"album": "Fixture album", "played_at": at, "ended_at": at, "duration": "3:00"}
	page := func(rows ...any) []byte {
		payload, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		chunk, err := json.Marshal([]any{1, "17:" + string(payload) + "\n"})
		if err != nil {
			t.Fatal(err)
		}
		return []byte("<script>self.__next_f.push(" + string(chunk) + ")</script>")
	}
	data := page(program, track, track)
	shows := parseTheCurrentSchedule(data, at)
	if len(shows) != 1 || !shows[0].PublisherDated || shows[0].Presenter != "Fixture host" || shows[0].AiringID != "the-current-17" {
		t.Fatalf("schedule: %+v", shows)
	}
	if rows := parseTheCurrentSchedule(data, at.AddDate(0, 0, 1)); len(rows) != 0 {
		t.Fatal("retimed a publisher airing to another date")
	}
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture artist", Title: "Fixture song"}
	got, ok := matchTheCurrentPlay(data, item, at.Add(time.Minute))
	if !ok || got.Album != "Fixture album" || !got.Airdate.Equal(at) || !got.EndsAt.Equal(at.Add(3*time.Minute)) {
		t.Fatalf("match: %+v %v", got, ok)
	}
	if _, ok := matchTheCurrentPlay(data, item, at.Add(10*time.Minute)); ok {
		t.Fatal("expired play matched")
	}
	other := map[string]any{"song_type": "PopularSong", "artist": "Fixture artist", "title": "Fixture song", "played_at": at.Add(10 * time.Second), "duration": "3:01"}
	if _, ok := matchTheCurrentPlay(page(track, other), item, at.Add(time.Minute)); ok {
		t.Fatal("ambiguous play matched")
	}
	endpoint := "https://current.stream.publicradio.org/current.aac"
	if _, _, read := radioPublisherAdapter(radio.Station{}, endpoint); read == nil || guideScheduleURL(radio.Station{StreamURL: endpoint}) != theCurrentScheduleURL {
		t.Fatal("exact stream endpoint did not wire the publisher")
	}
	if _, _, read := radioPublisherAdapter(radio.Station{Homepage: "https://www.thecurrent.org"}, strings.ReplaceAll(endpoint, "current.aac", "radioheartland.aac")); read != nil {
		t.Fatal("unrelated publisher stream accepted")
	}
}

func TestTheCurrentPublicScheduleMetadata(t *testing.T) {
	if os.Getenv("DJ_TEST_THE_CURRENT_SCHEDULE") != "1" {
		t.Skip("set DJ_TEST_THE_CURRENT_SCHEDULE=1 to check the public publisher schedule")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	schedule, err := readTheCurrentSchedule(ctx, time.Now(), true)
	if err != nil || len(schedule.Programs) == 0 {
		t.Fatalf("publisher schedule: %v", err)
	}
	t.Logf("Read %d dated publisher airings", len(schedule.Programs))
}
