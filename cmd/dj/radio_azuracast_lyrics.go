package main

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const radioPublisherSourcesFile = "radio-publisher-sources.json"

var azuraStationName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

func configuredAzuraPublisher(station string) string {
	path, err := appConfigPath(radioPublisherSourcesFile)
	if err != nil {
		return ""
	}
	config, err := readOptionalJSON[map[string]string](path)
	if err != nil {
		return ""
	}
	url, err := remote.URL(config[station], nil)
	if err != nil || url.Scheme != "https" || url.RawQuery != "" {
		return ""
	}
	if name, ok := strings.CutPrefix(url.Path, "/api/nowplaying/"); !ok || !azuraStationName.MatchString(name) {
		return ""
	}
	return url.String()
}

func readAzuraPublisherPlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return publisherRadioPlay{}, false
	}
	type song struct{ Artist, Title, Album string }
	type play struct {
		PlayedAt int64 `json:"played_at"`
		Duration int64
		Song     song
	}
	var response struct {
		Station struct {
			ID        json.Number
			Shortcode string
		}
		IsOnline    bool   `json:"is_online"`
		NowPlaying  play   `json:"now_playing"`
		SongHistory []play `json:"song_history"`
	}
	body, err := remote.ReadLimit(res.Body, 256<<10)
	if err != nil || json.Unmarshal(body, &response) != nil || !response.IsOnline {
		return publisherRadioPlay{}, false
	}
	key := strings.TrimPrefix(req.URL.Path, "/api/nowplaying/")
	if key == "" || key != response.Station.Shortcode && key != response.Station.ID.String() {
		return publisherRadioPlay{}, false
	}
	current := response.NowPlaying
	start := time.Unix(current.PlayedAt, 0)
	age := now.Sub(start)
	if current.Duration <= 0 || current.Duration > 12*60 || item.Duration > 0 && (item.Duration-time.Duration(current.Duration)*time.Second).Abs() > 5*time.Second {
		return publisherRadioPlay{Rejection: "duration mismatch"}, false
	}
	if age < 0 || age >= time.Duration(current.Duration)*time.Second {
		return publisherRadioPlay{Rejection: "stale or future airing"}, false
	}
	same := func(s song) bool {
		return item.SameTrackIdentity(metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: s.Artist, Title: s.Title})
	}
	if !same(current.Song) {
		return publisherRadioPlay{Rejection: "different recording"}, false
	}
	for _, prior := range response.SongHistory {
		priorTime := time.Unix(prior.PlayedAt, 0)
		if priorTime.After(start) || priorTime.Before(start) && now.Sub(priorTime) < 12*time.Minute && same(prior.Song) {
			return publisherRadioPlay{Rejection: "repeated or out-of-order airing"}, false
		}
	}
	return publisherRadioPlay{Artist: current.Song.Artist, Song: current.Song.Title, Album: current.Song.Album, Airdate: start, Publisher: "AzuraCast now playing"}, true
}
