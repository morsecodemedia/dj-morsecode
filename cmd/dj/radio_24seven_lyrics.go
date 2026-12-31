package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

func twentyFourSevenPlaylistURL(address string) string {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
		u.Port() != "" || u.RawQuery != "" || u.Fragment != "" || u.EscapedPath() != "/live" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "1980s.fm", "adagio.fm", "death.fm", "entranced.fm", "streamingsoundtracks.com":
		return "https://" + host + "/now-playing.php"
	}
	return ""
}

var twentyFourSevenRequests = struct {
	sync.Mutex
	last map[string]time.Time
}{last: make(map[string]time.Time)}

func readTwentyFourSevenRadioPlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	// The publisher asks for at least ten seconds between requests per station.
	twentyFourSevenRequests.Lock()
	early := now.Sub(twentyFourSevenRequests.last[address]) < 10*time.Second
	if !early {
		twentyFourSevenRequests.last[address] = now
	}
	twentyFourSevenRequests.Unlock()
	if early {
		return publisherRadioPlay{Rejection: "publisher polling interval"}, false
	}
	return fetchTwentyFourSevenRadioPlay(ctx, client, address, item, now)
}

func fetchTwentyFourSevenRadioPlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", directoryUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return publisherRadioPlay{}, false
	}
	var feed struct {
		SchemaVersion int       `json:"schema_version"`
		GeneratedAt   time.Time `json:"generated_at"`
		Status        string
		Station       struct {
			StreamURL string `json:"stream_url"`
		}
		Track *struct {
			PlayID               string    `json:"play_id"`
			StartedAt            time.Time `json:"started_at"`
			Duration             float64   `json:"duration_seconds"`
			Artist, Title, Album string
		}
	}
	body, err := remote.ReadLimit(resp.Body, 32<<10)
	if err != nil || json.Unmarshal(body, &feed) != nil || feed.SchemaVersion != 1 ||
		feed.Status != "playing" || feed.Track == nil || strings.TrimSpace(feed.Track.PlayID) == "" {
		return publisherRadioPlay{}, false
	}
	if twentyFourSevenPlaylistURL(feed.Station.StreamURL) != address {
		return publisherRadioPlay{Rejection: "different station"}, false
	}
	track := feed.Track
	if age := now.Sub(feed.GeneratedAt); age < -5*time.Second || age > time.Minute ||
		track.StartedAt.After(feed.GeneratedAt) || now.Sub(track.StartedAt) < 0 || now.Sub(track.StartedAt) > 12*time.Minute ||
		track.Duration < 0 || track.Duration > 12*60 {
		return publisherRadioPlay{Rejection: "stale or future airing"}, false
	}
	if track.Duration > 0 && now.Sub(track.StartedAt).Seconds() >= track.Duration {
		return publisherRadioPlay{Rejection: "expired airing"}, false
	}
	identity := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: track.Artist, Title: track.Title}
	if !item.SameTrackIdentity(identity) {
		return publisherRadioPlay{Rejection: "different recording"}, false
	}
	if item.Duration > 0 && track.Duration > 0 && (item.Duration-time.Duration(track.Duration*float64(time.Second))).Abs() > 3*time.Second {
		return publisherRadioPlay{Rejection: "different recording duration"}, false
	}
	// The feed's track ID is local to the station. Leave RecordingID
	// empty so the normal recording checks still govern synced lyrics.
	return publisherRadioPlay{Artist: track.Artist, Song: track.Title, Album: track.Album,
		Airdate: track.StartedAt, Publisher: "24seven.FM now playing"}, true
}
