package lrclib

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const baseURL = "https://lrclib.net"
const durationTolerance = 5 * time.Second

var lookupHTTPClient = remote.WithBudget(remote.Client(8*time.Second, ""), "lrclib")

type Result struct {
	ID           int     `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
	Lyricsfile   string  `json:"lyricsfile"`
}

func BestMatch(
	results []Result,
	duration time.Duration,
) (Result, bool) {
	return BestVersionMatch(results, "", "", "", duration)
}

func BestVersionMatch(results []Result, artist, title, album string, duration time.Duration) (Result, bool) {

	var best Result
	var bestDelta time.Duration
	found := false
	bestAlbum := false

	for _, result := range results {
		matches := func(want, present string) bool {
			return want == "" || strings.EqualFold(strings.Join(strings.Fields(want), " "), strings.Join(strings.Fields(present), " "))
		}
		if !matches(artist, result.ArtistName) || !matches(title, result.TrackName) {
			continue
		}

		if strings.TrimSpace(
			result.SyncedLyrics,
		) == "" &&
			strings.TrimSpace(
				result.PlainLyrics,
			) == "" {

			continue
		}

		resultDuration := time.Duration(
			result.Duration * float64(time.Second),
		)

		delta := resultDuration - duration

		if delta < 0 {
			delta = -delta
		}

		if duration > 0 && delta > durationTolerance {
			continue
		}

		albumMatch := album != "" && matches(album, result.AlbumName)
		if album != "" && strings.TrimSpace(result.AlbumName) != "" && !albumMatch {
			continue
		}
		if duration <= 0 && !albumMatch {
			continue
		}
		if !found || albumMatch && !bestAlbum || albumMatch == bestAlbum && delta < bestDelta {

			best = result
			bestDelta = delta
			bestAlbum = albumMatch
			found = true

		}

	}

	return best, found

}

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient() *Client {

	return &Client{
		BaseURL:    baseURL,
		HTTPClient: lookupHTTPClient,
	}

}

func (c *Client) Search(artist, title string) ([]Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return c.SearchContext(ctx, artist, title)
}

func (c *Client) SearchContext(ctx context.Context, artist, title string) ([]Result, error) {

	return c.search(ctx, artist, title, "")
}

func (c *Client) search(ctx context.Context, artist, title, album string) ([]Result, error) {
	endpoint, err := url.Parse(c.BaseURL + "/api/search")
	if err != nil {
		return nil, fmt.Errorf("parse LRCLIB URL: %w", err)
	}

	query := endpoint.Query()
	query.Set("track_name", title)

	if artist != "" {
		query.Set("artist_name", artist)
	}

	if album != "" {
		query.Set("album_name", album)
	}
	endpoint.RawQuery = query.Encode()

	request, err := http.NewRequestWithContext(ctx,
		http.MethodGet,
		endpoint.String(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create LRCLIB request: %w", err)
	}

	request.Header.Set(
		"User-Agent",
		"dj-morsecode/0.0.1 (https://github.com/morsecodemedia/dj-morsecode)",
	)

	response, err := c.HTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("search LRCLIB: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"LRCLIB returned status %s",
			response.Status,
		)
	}

	var results []Result

	data, err := remote.ReadLimit(response.Body, 2<<20)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &results); err != nil {
		return nil, fmt.Errorf("decode LRCLIB response: %w", err)
	}

	return results, nil

}
