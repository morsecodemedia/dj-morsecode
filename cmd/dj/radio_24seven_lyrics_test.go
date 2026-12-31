package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type twentyFourSevenFixtureTransport string

func (transport twentyFourSevenFixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(transport)))}, nil
}

func TestTwentyFourSevenPublisherEndpoint(t *testing.T) {
	for _, host := range []string{"1980s.fm", "adagio.fm", "death.fm", "entranced.fm", "streamingsoundtracks.com"} {
		address, scope, read := radioPublisherAdapter(radio.Station{}, "https://"+host+"/live")
		if address != "https://"+host+"/now-playing.php" || scope != "24seven-fm-now-playing" || read == nil {
			t.Errorf("expected a publisher adapter for %s", host)
		}
	}
	for _, address := range []string{"https://1980s.fm.evil.example/live", "https://1980s.fm/live?channel=other", "https://1980s.fm/other", "https://other@1980s.fm/live", "https://1980s.fm:9000/live"} {
		if got := twentyFourSevenPlaylistURL(address); got != "" {
			t.Errorf("unexpected publisher adapter for %s", address)
		}
	}
}

func TestTwentyFourSevenPublisherEvidence(t *testing.T) {
	now := time.Date(2026, 12, 31, 17, 0, 5, 0, time.UTC)
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Example Band", Title: "A Test Song", Duration: 3 * time.Minute}
	const fixture = `{
		"schema_version":1,"status":"playing","generated_at":"2026-12-31T17:00:00Z",
		"station":{"stream_url":"https://1980s.fm/live"},"track":{
			"id":"03021","play_id":"42","started_at":"2026-12-31T16:59:00Z",
			"artist":"Example Band","title":"A Test Song","album":"Synthetic Record","duration_seconds":180.2
		}
	}`
	cases := []struct{ name, body, rejected string }{
		{"match", fixture, ""},
		{"station", strings.Replace(fixture, "1980s.fm", "adagio.fm", 1), "different station"},
		{"track", strings.Replace(fixture, "A Test Song", "Other Song", 1), "different recording"},
		{"duration", strings.Replace(fixture, "180.2", "120", 1), "different recording duration"},
		{"expired", strings.Replace(fixture, "180.2", "60", 1), "expired airing"},
		{"future", strings.Replace(fixture, "16:59:00", "17:00:06", 1), "stale or future airing"},
		{"stale", strings.Replace(fixture, "17:00:00", "16:59:01", 1), "stale or future airing"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			client := &http.Client{Transport: twentyFourSevenFixtureTransport(tt.body)}
			play, ok := fetchTwentyFourSevenRadioPlay(t.Context(), client, "https://1980s.fm/now-playing.php", item, now)
			if tt.rejected == "" {
				if !ok || play.RecordingID != "" || play.Album != "Synthetic Record" || now.Sub(play.Airdate) != 65*time.Second {
					t.Fatalf("unexpected play: %+v (ok %v)", play, ok)
				}
			} else if ok || play.Rejection != tt.rejected {
				t.Fatalf("expected %s, got %+v (ok %v)", tt.rejected, play, ok)
			}
		})
	}
}
