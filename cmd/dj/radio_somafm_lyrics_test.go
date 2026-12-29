package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

func TestSomaPlaylistReplaysCalibratedClock(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture", Title: "Track"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"id":"groovesalad","songs":[{"artist":"Fixture","title":"Track","album":"Studio","date":"%d"}]}`, now.Add(-20*time.Second).Unix())
	}))
	defer server.Close()
	address := "/songs/groovesalad.json"
	if got := somaPlaylistURL("http://ice2.somafm.com/groovesalad-128-aac"); got != "https://somafm.com"+address {
		t.Fatal(got)
	}
	if got := somaPlaylistURL("https://ice2.somafm.com.example/groovesalad-128-aac"); got != "" {
		t.Fatal(got)
	}
	play, ok := readSomaRadioPlay(t.Context(), server.Client(), server.URL+address, item, now)
	if !ok || play.Album != "Studio" {
		t.Fatalf("publisher result %+v, %t", play, ok)
	}
	m := model{CurrentStationID: "fixture", LastTrack: "track", RadioTrackGeneration: 1, PlaybackItem: item, Song: music.Song{Album: "Studio", Timeline: []music.Cue{{Time: time.Second}}},
		RadioLyricsClock: radioLyricClock{track: "track", root: 1, entry: 1, position: time.Minute, sample: now, playing: true, calibrated: true, correction: -2 * time.Second}}
	msg := radioPublisherLyricsMsg{track: "track", station: "fixture", generation: 1, play: play, ok: true}
	next, _ := m.receiveRadioPublisherLyrics(msg, now)
	m = next.(model)
	sample := playbackSnapshot{Valid: true, RootID: 1, EntryID: 1, Position: time.Minute}
	var maxDrift time.Duration
	for _, step := range []struct {
		at, position int
		idle, valid  bool
		expected     int
	}{
		{1, 61, false, true, 19}, {2, 61, true, true, 19}, {3, 61, false, false, 19}, {4, 61, false, true, 19}, {5, 62, false, true, 20},
	} {
		sample.Position = time.Duration(step.position) * time.Second
		sample.IsIdle, sample.Valid = step.idle, step.valid
		m.RadioLyricsClock.samplePlayback(sample, now.Add(time.Duration(step.at)*time.Second))
		maxDrift = max(maxDrift, (m.playbackPosition() - time.Duration(step.expected)*time.Second).Abs())
	}
	t.Logf("maximum synthetic cue drift: %s", maxDrift)
	if maxDrift > 20*time.Millisecond || !m.RadioLyricsClock.anchored {
		t.Fatalf("drift %s, anchor %t", maxDrift, m.RadioLyricsClock.anchored)
	}
	sample.RootID, sample.EntryID = 2, 2
	m = m.updateRadioLyricClock(sample, playbackTrack{TrackID: "track", Observed: true}, item, now.Add(6*time.Second))
	if m.RadioLyricsClock.anchored {
		t.Fatal("reconnect inherited its old lyric timing")
	}
	m.RadioTrackGeneration++
	m.RadioLyricsClock.calibrated = true
	next, _ = m.receiveRadioPublisherLyrics(msg, now.Add(6*time.Second))
	if next.(model).RadioLyricsClock.anchored {
		t.Fatal("earlier generation re-anchored reconnect")
	}
}

func TestSomaPlaylistRejectsStaleAmbiguousAndMismatchedRows(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture", Title: "Track"}
	for _, fixture := range []struct {
		name, channel, first string
		age                  time.Duration
		repeat               bool
	}{
		{"stale", "lush", "Track", 13 * time.Minute, false},
		{"other channel", "dronezone", "Track", time.Minute, false},
		{"wrong version", "lush", "Track (Live)", time.Minute, false},
		{"recent repeat", "lush", "Track", time.Minute, true},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				repeat := ""
				if fixture.repeat {
					repeat = fmt.Sprintf(`,{"artist":"Fixture","title":"Track","date":"%d"}`, now.Add(-3*time.Minute).Unix())
				}
				fmt.Fprintf(w, `{"id":%q,"songs":[{"artist":"Fixture","title":%q,"date":"%d"}%s]}`, fixture.channel, fixture.first, now.Add(-fixture.age).Unix(), repeat)
			}))
			defer server.Close()
			if _, ok := readSomaRadioPlay(t.Context(), server.Client(), server.URL+"/songs/lush.json", item, now); ok {
				t.Fatal("unsafe publisher result accepted")
			}
		})
	}
}
