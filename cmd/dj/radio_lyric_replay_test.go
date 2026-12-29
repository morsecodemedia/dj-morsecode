package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/lrclib"
	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

func TestRadioLyricReplay(t *testing.T) {
	for _, fixture := range []struct {
		name, album, providerAlbum string
		want                       int
	}{
		{"matching studio recording", "Studio", "Studio", 17},
		{"incompatible alternate recording", "Studio", "Live", 0},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			setStationImportConfig(t)
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/songs/lush.json":
					fmt.Fprintf(w, `{"id":"lush","songs":[{"artist":"Fixture","title":"Song","album":%q,"date":"%d"}]}`, fixture.album, now.Add(-2*time.Second).Unix())
				default:
					_ = json.NewEncoder(w).Encode([]lrclib.Result{
						{ID: 11, ArtistName: "Fixture", TrackName: "Song (Live)", AlbumName: "Live", Duration: 180, SyncedLyrics: "[00:01.000]Wrong cue"},
						{ID: 17, ArtistName: "Fixture", TrackName: "Song", AlbumName: fixture.providerAlbum, Duration: 180, SyncedLyrics: "[00:03.000]Fixture cue"},
					})
				}
			}))
			defer server.Close()
			item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture", Title: "Song"}
			m := model{CurrentStationID: "fixture", LastTrack: "track", PlaybackItem: item, RadioTrackGeneration: 1,
				Song:             music.Song{Artist: item.Artist, Title: item.Title},
				RadioLyricsClock: radioLyricClock{root: 1, entry: 1, track: "track", sample: now, position: time.Minute, playing: true, calibrated: true}}
			play, ok := readSomaRadioPlay(t.Context(), server.Client(), server.URL+"/songs/lush.json", item, now)
			if !ok {
				t.Fatal("publisher fixture failed")
			}
			next, _ := m.receiveRadioPublisherLyrics(radioPublisherLyricsMsg{generation: 1, track: "track", station: "fixture", play: play, ok: true}, now)
			m = next.(model)
			client := lrclib.Client{BaseURL: server.URL, HTTPClient: server.Client()}
			match, err := client.FindRadioLyrics(t.Context(), m.Song.Artist, m.Song.Title, m.Song.Album, 0)
			if err != nil {
				t.Fatal(err)
			}
			next, _ = m.updateLyrics(lrclibSongMsg{TrackID: m.LastTrack, Request: m.LyricsRequest, Content: match.Content, Song: lyrics.FromString(match.Content), Provisional: !match.Timed, ProviderRecordID: match.RecordID})
			m = next.(model)
			var drift, first time.Duration
			first = -1
			wrong := 0
			for _, step := range []struct {
				wall, position, expected time.Duration
				idle                     bool
			}{
				{0, 60, 2, false}, {1, 61, 3, false}, {2, 61, 3, true}, {3, 61, 3, false}, {4, 62, 4, false},
			} {
				m.RadioLyricsClock.samplePlayback(playbackSnapshot{Valid: true, RootID: 1, EntryID: 1, Position: step.position * time.Second, IsIdle: step.idle}, now.Add(step.wall*time.Second))
				timeline := m.playbackLyricsSong().Timeline
				if len(timeline) > 0 && !step.idle {
					if fixture.want == 0 || m.LyricProviderRecordID != fixture.want {
						wrong++
					}
					if first < 0 && m.playbackPosition() >= timeline[0].Time {
						first = step.wall * time.Second
					}
					drift = max(drift, (m.playbackPosition() - step.expected*time.Second).Abs())
				}
			}
			firstResult := "unavailable"
			if first >= 0 {
				firstResult = first.String()
			}
			t.Logf("max_cue_drift=%s first_reliable_cue=%s wrong_version_samples=%d", drift, firstResult, wrong)
			if wrong != 0 || drift > 20*time.Millisecond || fixture.want != 0 && first != time.Second || fixture.want == 0 && first >= 0 {
				t.Fatalf("unexpected replay result: record %d", m.LyricProviderRecordID)
			}
		})
	}
}
