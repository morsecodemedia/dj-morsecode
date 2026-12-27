package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

func TestRadioLyricClockTracksAudioWithoutRetuneOrMetadataJumps(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	s := playbackSnapshot{Valid: true, RootID: 1, EntryID: 1, Position: 100 * time.Second}
	a := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "A", Title: "Track 1"}
	b := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "B", Title: "Track 2"}
	m := model{CurrentStationID: "fixture", PlaybackItem: a, LastTrack: "1", Song: music.Song{Timeline: []music.Cue{{Time: time.Second}}}}
	m = m.updateRadioLyricClock(s, playbackTrack{TrackID: "1", Observed: true}, metadata.PlaybackItem{}, now)
	if m.RadioLyricsClock.anchored || len(m.playbackLyricsSong().Timeline) != 0 {
		t.Fatal("mid-track tune showed synthetic timing")
	}
	now = now.Add(time.Second)
	s.Position += time.Second
	m.PlaybackItem = b
	m = m.updateRadioLyricClock(s, playbackTrack{TrackID: "2", Observed: true}, a, now)
	m.LastTrack = "2"
	if !m.RadioLyricsClock.anchored || len(m.playbackLyricsSong().Timeline) == 0 {
		t.Fatal("observed transition did not establish baseline")
	}
	for i := 1; i <= 3; i++ {
		now = now.Add(time.Second)
		s.Position += time.Second
		m = m.updateRadioLyricClock(s, playbackTrack{TrackID: "2", Observed: true}, b, now)
	}
	if m.playbackPosition() != 3*time.Second {
		t.Fatal(m.playbackPosition())
	}
	s.Paused = true
	now = now.Add(time.Second)
	m = m.updateRadioLyricClock(s, playbackTrack{TrackID: "2", Observed: true}, b, now)
	s.Paused = false
	now = now.Add(20 * time.Second)
	m = m.updateRadioLyricClock(s, playbackTrack{TrackID: "2", Observed: true}, b, now)
	if m.playbackPosition() != 3*time.Second {
		t.Fatal("pause changed audible position", m.playbackPosition())
	}
	s.Position += 40 * time.Second
	m = m.updateRadioLyricClock(s, playbackTrack{TrackID: "2", Observed: true}, b, now.Add(time.Second))
	if len(m.playbackLyricsSong().Timeline) != 0 {
		t.Fatal("stream discontinuity preserved unsafe sync")
	}
}

func TestPublisherPlaylistUsesTrackIdentityAndRejectsRepeatedAirtimes(t *testing.T) {
	now := time.Now().UTC()
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Artist", Title: "Title"}
	for _, repeated := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			other := "Different title"
			if repeated {
				other = item.Title
			}
			fmt.Fprintf(w, `{"results":[{"artist":"Artist","song":"Title","album":"Recording","play_type":"trackplay","airdate":%q},{"artist":"Artist","song":%q,"play_type":"trackplay","airdate":%q}]}`,
				now.Add(-time.Minute).Format(time.RFC3339), other, now.Add(-2*time.Minute).Format(time.RFC3339))
		}))
		play, ok := readPublisherRadioPlay(context.Background(), server.Client(), server.URL, item, now)
		server.Close()
		if ok == repeated || (ok && play.Album != "Recording") {
			t.Fatalf("repeated %v: %+v %v", repeated, play, ok)
		}
	}
}

func TestRadioLyricResultFromEarlierPlayCannotReplaceCurrentLyrics(t *testing.T) {
	m := model{CurrentStationID: "fixture", LastTrack: "same-track", LyricsRequest: 3, LyricsState: lyricsSearching}
	stale := lrclibSongMsg{TrackID: m.LastTrack, Request: 1, Song: music.Song{Lyrics: "Stale fixture"}}
	next, _ := m.updateLyrics(stale)
	if next.(model).Song.Lyrics != "" {
		t.Fatal("accepted an earlier play's request")
	}
}

func TestPublisherAirtimeRequiresCalibrationAndDisablesStudioSyncForLivePerformance(t *testing.T) {
	now := time.Now()
	m := model{
		CurrentStationID: "fixture", LastTrack: "track", RadioTrackGeneration: 2,
		Song:             music.Song{Album: "Fixture album", Timeline: []music.Cue{{Time: time.Second}}},
		RadioLyricsClock: radioLyricClock{track: "track", sample: now.Add(-time.Second), playing: true, correction: -4 * time.Second},
	}
	msg := radioPublisherLyricsMsg{generation: 2, track: "track", station: "fixture", ok: true,
		play: publisherRadioPlay{Airdate: now.Add(-31 * time.Second)}}
	next, _ := m.receiveRadioPublisherLyrics(msg, now)
	if next.(model).RadioLyricsClock.anchored {
		t.Fatal("publisher airtime used without station calibration")
	}
	m.RadioLyricsClock.calibrated = true
	next, _ = m.receiveRadioPublisherLyrics(msg, now)
	m = next.(model)
	if m.playbackPosition() != 26*time.Second || len(m.playbackLyricsSong().Timeline) != 1 {
		t.Fatalf("calibrated publisher clock: %+v", m.RadioLyricsClock)
	}
	msg.play.LivePerformance = true
	next, _ = m.receiveRadioPublisherLyrics(msg, now)
	if len(next.(model).playbackLyricsSong().Timeline) > 0 {
		t.Fatal("studio cue timing used for publisher-labeled live performance")
	}
}
