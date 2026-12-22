package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestDirectoryReviewSavesOnlyAfterExplicitApproval(t *testing.T) {
	setStationImportConfig(t)
	t.Setenv("DJ_MORSECODE_SAMPLE_STATION", "")
	t.Setenv("DJ_MORSECODE_STATION_CLASSIFIER", "")
	initial := radio.Stations
	t.Cleanup(func() { radio.Stations = initial })
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Icy-Name", "Directory Review Fixture")
		w.Header().Set("Icy-Genre", "Ambient")
	}))
	defer fixture.Close()
	m := model{}.openStationDirectory()
	m.Directory.Searching = false
	m.Directory.Results = []directoryStation{{ID: "directory-id", Name: "Fixture", URL: fixture.URL, Tags: "ambient,focus"}}
	direct, cmd := m.updateDirectoryKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = direct.(model).updateDirectoryResult(cmd().(directoryMsg))
	if m.Directory.Draft == nil {
		t.Fatal(m.Directory.Status)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	before := len(catalog.Stations())
	m = m.updateDirectoryReview(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	catalog, err = radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	if len(stations) != before+1 || stations[len(stations)-1].StreamURL != fixture.URL || m.Directory.Draft != nil {
		t.Fatalf("review was not saved: %s", m.Directory.Status)
	}
}

func TestProgrammedCooldownUsesWorkingAlternativeAndManualSuccessClearsIt(t *testing.T) {
	setStationImportConfig(t)
	initial := radio.Stations
	t.Cleanup(func() { radio.Stations = initial })
	radio.Stations = []radio.Station{{ID: "cooling", Name: "Cooling", Genre: "Fixture"}, {ID: "working", Name: "Working", Genre: "Fixture"}}
	sink := observation.OpenUserListeningSink()
	for range radio.StationHealthWarningThreshold {
		if err := sink.RecordStation(observation.StationObservation{StationID: "cooling", Kind: observation.StationTuneFailed, ObservedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	m := model{ObservationHistory: observation.OpenUserListeningSink()}
	intent := radio.GenreIntent("Fixture")
	station, _, ok := m.chooseProgrammedStation(intent, nil)
	if !ok || station.ID != "working" {
		t.Fatalf("station during cooldown: %+v", station)
	}
	station, _, ok = m.chooseProgrammedStation(intent, []string{"working"})
	if !ok || station.ID != "cooling" {
		t.Fatal("cooldown excluded the only eligible station")
	}
	if err := sink.RecordStation(observation.StationObservation{StationID: "cooling", Kind: observation.StationTuneConfirmed, ObservedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m.ObservationHistory = observation.OpenUserListeningSink()
	if len(m.stationHealthWarnings()) != 0 {
		t.Fatal("successful tune did not clear cooldown")
	}
}

func TestNewEpisodesKeepsCachedUnfinishedItemsAndRestoresStatus(t *testing.T) {
	setStationImportConfig(t)
	path, records, err := openEpisodeStatus()
	if err != nil {
		t.Fatal(err)
	}
	feedURL := "https://example.test/feed"
	sourceRef := source.Source{Kind: source.KindPodcast, URI: feedURL}
	current := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{Source: sourceRef, ID: "current"}, PublishedAt: time.Now()}
	finished := current
	finished.Ref.ID = "finished"
	m := model{EpisodeStatusPath: path, EpisodeRecords: records, PodcastSubscriptions: []podcastSubscription{{URL: feedURL}},
		EpisodeCache: map[string]podcast.Feed{feedURL: {Episodes: []source.MediaItem{current, finished}}},
		Podcasts:     podcastView{Open: true, New: true, Request: 1},
	}
	if !m.setEpisodeStatus(current, episodeStarted) || !m.setEpisodeStatus(finished, episodeFinished) {
		t.Fatal(m.PlaybackStatus)
	}
	m = m.storeMediaPosition(current, time.Minute)
	_, m.EpisodeRecords, err = openEpisodeStatus()
	if err != nil {
		t.Fatal(err)
	}
	m = m.updateEpisodeCache(episodeCacheMsg{Request: 1, Failures: 1})
	if episodes := m.recentEpisodes(); len(episodes) != 1 || episodes[0].Ref.ID != "current" {
		t.Fatalf("cached new episodes: %+v", episodes)
	}
	if m.unfinishedEpisode().Ref.ID != "current" {
		t.Fatal("unfinished episode was unavailable from Home")
	}
}

func TestTranscriptSearchSelectsTheMatchingCue(t *testing.T) {
	m := model{Width: 24, Transcript: transcriptView{Data: podcast.Transcript{Timed: true, Cues: []podcast.Cue{
		{Text: "First transcript line"},
		{Start: time.Second, Text: "Second line with a match"},
		{Start: 2 * time.Second, Text: "Third line with another match"},
	}}}}
	for _, key := range []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("/")}, {Type: tea.KeyRunes, Runes: []rune("MATCH")}, {Type: tea.KeyEnter}} {
		m = m.updateTranscriptKey(key)
	}
	_, _, rows, cues := m.transcriptRows()
	if len(rows) != 2 || cues[0] != 1 || m.Transcript.Offset != rows[0] {
		t.Fatalf("search rows %v cues %v", rows, cues)
	}
	m = m.updateTranscriptKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	if m.Transcript.Offset != rows[1] {
		t.Fatal("next result did not select the next cue")
	}
}
