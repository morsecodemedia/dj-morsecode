package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

var somaStreamHost = regexp.MustCompile(`^ice[0-9]+\.somafm\.com$`)
var somaStreamPath = regexp.MustCompile(`^/([a-z0-9]+)-[0-9]+-(aac|mp3)$`)

func somaPlaylistURL(address string) string {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || !somaStreamHost.MatchString(u.Hostname()) {
		return ""
	}
	path := somaStreamPath.FindStringSubmatch(u.Path)
	if len(path) == 0 {
		return ""
	}
	return "https://somafm.com/songs/" + path[1] + ".json"
}

func readSomaRadioPlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return publisherRadioPlay{}, false
	}
	if header := resp.Header.Get("Age"); header != "" {
		age, err := strconv.Atoi(header)
		if err != nil || age < 0 || age > 15 {
			return publisherRadioPlay{}, false
		}
	}
	var page struct {
		ID    string
		Songs []struct{ Artist, Title, Album, Date string }
	}
	body, err := remote.ReadLimit(resp.Body, 128<<10)
	channel := strings.TrimSuffix(strings.TrimPrefix(req.URL.Path, "/songs/"), ".json")
	if err != nil || json.Unmarshal(body, &page) != nil || len(page.Songs) == 0 || page.ID != channel {
		return publisherRadioPlay{}, false
	}
	first := page.Songs[0]
	epoch, err := strconv.ParseInt(first.Date, 10, 64)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	airdate := time.Unix(epoch, 0)
	match := func(artist, title string) bool {
		return item.SameTrackIdentity(metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: artist, Title: title})
	}
	if now.Sub(airdate) < 0 || now.Sub(airdate) > 12*time.Minute {
		return publisherRadioPlay{Rejection: "stale or future airing"}, false
	}
	if !match(first.Artist, first.Title) {
		return publisherRadioPlay{Rejection: "different recording"}, false
	}
	for _, song := range page.Songs[1:] {
		played, err := strconv.ParseInt(song.Date, 10, 64)
		if err != nil {
			continue
		}
		prior := time.Unix(played, 0)
		if prior.After(airdate) || played != epoch && now.Sub(prior) <= 12*time.Minute && match(song.Artist, song.Title) {
			return publisherRadioPlay{Rejection: "repeated or out-of-order airing"}, false
		}
	}
	return publisherRadioPlay{Artist: first.Artist, Song: first.Title, Album: first.Album, Airdate: airdate, Publisher: "SomaFM playlist"}, true
}
