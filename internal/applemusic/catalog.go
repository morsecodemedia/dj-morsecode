// Package applemusic provides storefront catalog lookup and Apple Music links.
package applemusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const (
	TokenEnv      = "DJ_MORSECODE_APPLE_MUSIC_DEVELOPER_TOKEN"
	StorefrontEnv = "DJ_MORSECODE_APPLE_MUSIC_STOREFRONT"
)

var storefrontCode = regexp.MustCompile(`^[a-z]{2}$`)
var catalogID = regexp.MustCompile(`^[0-9]+$`)

type Catalog struct {
	token, storefront, base string
	client                  *http.Client
}

type Result struct {
	Name, Artist, Kind, URL string
}

func New(token, storefront string) (*Catalog, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, nil
	}
	storefront = strings.ToLower(strings.TrimSpace(storefront))
	if storefront == "" {
		storefront = "us"
	}
	if !storefrontCode.MatchString(storefront) {
		return nil, errors.New("Apple Music storefront must be a two-letter country code")
	}
	client := remote.WithBudget(remote.Client(8*time.Second, ""), "applemusic")
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Catalog{token: token, storefront: storefront, base: "https://api.music.apple.com", client: client}, nil
}

func (c *Catalog) Search(ctx context.Context, term string) ([]Result, error) {
	params := url.Values{"term": {term}, "types": {"songs,albums"}, "limit": {"6"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v1/catalog/"+c.storefront+"/search?"+params.Encode(), nil)
	if err != nil {
		return nil, errors.New("could not build Apple Music search")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	res, err := c.client.Do(req)
	if err != nil {
		return nil, errors.New("could not reach Apple Music")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, errors.New("Apple Music rejected the developer token. Check its permissions or replace it")
	case http.StatusNotFound:
		return nil, fmt.Errorf("Apple Music storefront %q is unavailable", c.storefront)
	case http.StatusTooManyRequests:
		return nil, errors.New("Apple Music rate limit reached. Try again later")
	default:
		return nil, fmt.Errorf("Apple Music returned HTTP %d", res.StatusCode)
	}
	data, err := remote.ReadLimit(res.Body, 1<<20)
	if err != nil {
		return nil, err
	}
	var response struct {
		Results map[string]struct {
			Data []struct {
				Attributes struct{ Name, ArtistName, URL string }
			}
		}
	}
	if json.Unmarshal(data, &response) != nil {
		return nil, errors.New("invalid Apple Music response")
	}
	var results []Result
	for _, group := range []string{"songs", "albums"} {
		for _, item := range response.Results[group].Data {
			a := item.Attributes
			link, ok := Link(a.URL, c.storefront)
			if ok && strings.TrimSpace(a.Name) != "" {
				results = append(results, Result{Name: a.Name, Artist: a.ArtistName, Kind: strings.TrimSuffix(group, "s"), URL: link})
			}
		}
	}
	return results, nil
}

// Link accepts official Apple Music catalog URLs for the given storefront.
// An empty storefront permits any valid storefront for browser handoff.
func Link(raw, storefront string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "music.apple.com") || u.User != nil {
		return "", false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if (len(parts) != 3 && len(parts) != 4) || !storefrontCode.MatchString(parts[0]) || (storefront != "" && storefront != parts[0]) ||
		(parts[1] != "album" && parts[1] != "song") || !catalogID.MatchString(parts[len(parts)-1]) ||
		(len(parts) == 4 && (parts[2] == "" || parts[2] == "." || parts[2] == "..")) {
		return "", false
	}
	query := url.Values{}
	if track := u.Query().Get("i"); catalogID.MatchString(track) {
		query.Set("i", track)
	}
	u.RawQuery, u.ForceQuery = query.Encode(), false
	u.Host, u.Fragment = "music.apple.com", ""
	return u.String(), true
}
