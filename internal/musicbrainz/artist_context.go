package musicbrainz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

type ArtistContextProvider struct {
	client *Client
	cache  sync.Map
}

func NewArtistContextProvider(client *Client) *ArtistContextProvider {
	return &ArtistContextProvider{client: client}
}

func (p *ArtistContextProvider) Contextualize(ctx context.Context, track metadata.CanonicalTrack) (metadata.TrackContext, bool, error) {
	id, ok := identifierValue(track.Identifiers, metadata.IdentifierMusicBrainzArtist)
	if !ok {
		return metadata.TrackContext{}, false, nil
	}
	if value, cached := p.cache.Load(id); cached {
		return value.(metadata.TrackContext), true, nil
	}
	artist, err := p.client.lookupArtist(ctx, id)
	if err != nil {
		return metadata.TrackContext{}, false, err
	}
	if artist.Name == "" {
		return metadata.TrackContext{}, false, nil
	}
	result := metadata.TrackContext{Artist: artist}
	if artist.Type == "Group" && len(artist.Begin) >= 4 {
		if year, err := strconv.Atoi(artist.Begin[:4]); err == nil && year > 0 && year <= time.Now().Year() {
			result.Notes = []metadata.TrackNote{{
				Text: fmt.Sprintf("%s formed in %d.", artist.Name, year), Source: "MusicBrainz", URL: artist.URL,
			}}
		}
	}
	p.cache.Store(id, result)
	return result, true, nil
}

func (c *Client) lookupArtist(ctx context.Context, id string) (metadata.ArtistContext, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/artist/"+url.PathEscape(id)+"?fmt=json", nil)
	if err != nil {
		return metadata.ArtistContext{}, err
	}
	request.Header.Set("User-Agent", c.userAgent)
	if err := c.waitForRequest(ctx); err != nil {
		return metadata.ArtistContext{}, err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return metadata.ArtistContext{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return metadata.ArtistContext{}, fmt.Errorf("musicbrainz artist lookup failed: %s", response.Status)
	}
	type area struct {
		Name string `json:"name"`
	}
	var artist struct {
		Name           string `json:"name"`
		Type           string `json:"type"`
		Disambiguation string `json:"disambiguation"`
		Area           area   `json:"area"`
		BeginArea      area   `json:"begin-area"`
		LifeSpan       struct {
			Begin string `json:"begin"`
		} `json:"life-span"`
	}
	if err := json.NewDecoder(response.Body).Decode(&artist); err != nil {
		return metadata.ArtistContext{}, err
	}
	return metadata.ArtistContext{
		Name: artist.Name, Type: artist.Type, Disambiguation: artist.Disambiguation,
		Begin: artist.LifeSpan.Begin, BeginArea: artist.BeginArea.Name, Area: artist.Area.Name,
		URL: "https://musicbrainz.org/artist/" + url.PathEscape(id),
	}, nil
}
