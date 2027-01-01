// Package jellyfin provides music search and direct play against a configured server.
package jellyfin

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Client struct {
	base, username, password, deviceID string
	libraryID                          string
	http                               *http.Client
	relay                              *remote.StreamRelay

	mu      sync.Mutex
	session session
}

type session struct {
	AccessToken string
	User        struct{ ID string }
}

var itemID = regexp.MustCompile(`^[[:xdigit:]]{32}$|^[[:xdigit:]]{8}(-[[:xdigit:]]{4}){3}-[[:xdigit:]]{12}$`)

func Open(address, username, password string) (*Client, func(), error) {
	return OpenNamed("", address, username, password)
}

func OpenNamed(id, address, username, password string) (*Client, func(), error) {
	username = strings.TrimSpace(username)
	if address == "" && username == "" && password == "" {
		return nil, nil, nil
	}
	parsed, err := remote.URL(address, nil)
	if err != nil || parsed.RawQuery != "" || username == "" {
		return nil, nil, errors.New("set a Jellyfin server URL and account username")
	}
	ip := net.ParseIP(parsed.Hostname())
	if parsed.Scheme != "https" && !strings.EqualFold(parsed.Hostname(), "localhost") && (ip == nil || !ip.IsLoopback()) {
		return nil, nil, errors.New("use HTTPS for a remote Jellyfin server")
	}
	relay, closeRelay, err := remote.OpenStreamRelay()
	if err != nil {
		return nil, nil, err
	}
	base := strings.TrimRight(parsed.String(), "/")
	transport := remote.Client(12*time.Second, base)
	transport.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	hostname, _ := os.Hostname()
	device := sha256.Sum256([]byte("DJ MorseCode\x00" + hostname + "\x00" + base + "\x00" + strings.ToLower(username)))
	client := &Client{base: base, libraryID: id, username: username, password: password, deviceID: fmt.Sprintf("%x", device[:16]), http: transport, relay: relay}
	return client, func() { closeRelay(); transport.CloseIdleConnections() }, nil
}

func (c *Client) authorization(token string) string {
	return fmt.Sprintf(`MediaBrowser Client="DJ%%20MorseCode", Device="Terminal", DeviceId="%s", Version="1.0", Token="%s"`, c.deviceID, url.PathEscape(token))
}

func (c *Client) authenticate(ctx context.Context) (session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session.AccessToken != "" {
		return c.session, nil
	}
	body, err := json.Marshal(struct{ Username, Pw string }{c.username, c.password})
	if err != nil {
		return session{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/Users/AuthenticateByName", bytes.NewReader(body))
	if err != nil {
		return session{}, errors.New("could not build Jellyfin login request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.authorization(""))
	var result session
	if err := c.readJSON(req, &result); err != nil {
		return session{}, err
	}
	if result.AccessToken == "" || !itemID.MatchString(result.User.ID) {
		return session{}, errors.New("Jellyfin returned an incomplete login")
	}
	c.session = result
	return result, nil
}

type statusError int

func (e statusError) Error() string {
	if e == http.StatusUnauthorized || e == http.StatusForbidden {
		return "Jellyfin rejected access. Check the account credentials and music library permissions."
	}
	return fmt.Sprintf("Jellyfin returned HTTP %d", e)
}

func (c *Client) readJSON(req *http.Request, dest any) error {
	req.Header.Set("Accept", "application/json")
	response, err := remote.WithBudget(c.http, "jellyfin").Do(req)
	if err != nil {
		return errors.New("could not reach Jellyfin")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return statusError(response.StatusCode)
	}
	data, err := remote.ReadLimit(response.Body, 4<<20)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, dest) != nil {
		return errors.New("invalid Jellyfin response")
	}
	return nil
}

type item struct {
	RunTimeTicks                       int64
	Genres                             []string
	ID, Name, Type, Album, AlbumArtist string
	AlbumID                            string
	Artists                            []string
	ProviderIDs                        map[string]string `json:"ProviderIds"`
	IndexNumber, ParentIndexNumber     int
}

type itemPage struct {
	Items            []item
	TotalRecordCount int
}

func (c *Client) query(ctx context.Context, params url.Values) (itemPage, error) {
	for attempt := 0; attempt < 2; attempt++ {
		login, err := c.authenticate(ctx)
		if err != nil {
			return itemPage{}, err
		}
		params.Set("UserId", login.User.ID)
		params.Set("EnableImages", "false")
		params.Set("EnableUserData", "false")
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/Items?"+params.Encode(), nil)
		if err != nil {
			return itemPage{}, errors.New("could not build Jellyfin library request")
		}
		req.Header.Set("Authorization", c.authorization(login.AccessToken))
		var result itemPage
		err = c.readJSON(req, &result)
		if err != statusError(http.StatusUnauthorized) || attempt == 1 {
			return result, err
		}
		c.mu.Lock()
		if c.session.AccessToken == login.AccessToken {
			c.session = session{}
		}
		c.mu.Unlock()
	}
	return itemPage{}, errors.New("Jellyfin session unavailable")
}

func (c *Client) items(entries []item) []source.MediaItem {
	var items []source.MediaItem
	for _, entry := range entries {
		if !itemID.MatchString(entry.ID) || entry.Name == "" {
			continue
		}
		kind := map[string]source.MediaKind{"Audio": source.MediaTrack, "MusicAlbum": source.MediaAlbum, "MusicArtist": source.MediaArtist}[entry.Type]
		if kind == source.MediaUnknown {
			continue
		}
		artist := strings.Join(entry.Artists, ", ")
		if artist == "" {
			artist = entry.AlbumArtist
		}
		var recordingID string
		if kind == source.MediaTrack {
			for key, value := range entry.ProviderIDs {
				if strings.EqualFold(key, "MusicBrainzRecording") {
					recordingID = strings.ToLower(value)
					break
				}
			}
		}
		items = append(items, source.MediaItem{Kind: kind, Title: entry.Name, Artist: artist, Album: entry.Album, AlbumArtist: entry.AlbumArtist, AlbumID: entry.AlbumID,
			RecordingID: recordingID,
			Duration:    time.Duration(max(0, min(entry.RunTimeTicks, 1000000000000000))) * 100, Genre: strings.Join(entry.Genres, ", "),
			DiscNumber: entry.ParentIndexNumber, TrackNumber: entry.IndexNumber, Ref: source.ItemRef{
				Source: source.Source{Kind: source.KindJellyfin, URI: c.base, ID: c.sourceID()}, ID: entry.ID, Name: entry.Name,
			}})
	}
	return items
}

func (c *Client) CatalogSource() source.Source {
	return source.Source{Kind: source.KindJellyfin, ID: c.sourceID(), URI: c.base}
}

func (c *Client) CatalogTrackPage(ctx context.Context, offset, limit int) ([]source.MediaItem, int, error) {
	result, err := c.query(ctx, url.Values{
		"IncludeItemTypes": {"Audio"}, "Recursive": {"true"}, "EnableTotalRecordCount": {"true"},
		"StartIndex": {strconv.Itoa(offset)}, "Limit": {strconv.Itoa(limit)}, "SortBy": {"SortName,DateCreated"}, "SortOrder": {"Ascending"},
	})
	if err != nil {
		return nil, 0, err
	}
	if len(result.Items) < limit && result.TotalRecordCount > offset+len(result.Items) {
		return nil, 0, errors.New("Jellyfin returned an incomplete page")
	}
	return c.items(result.Items), len(result.Items), nil
}

func (c *Client) Search(ctx context.Context, query string) ([]source.MediaItem, error) {
	return c.search(ctx, query, "Audio")
}

// FindRecording narrows the server request by title and requires a distinct
// recording identifier in the returned metadata. MusicBrainzTrack can identify
// a release track and cannot be used to verify a recording copy.
func (c *Client) FindRecording(ctx context.Context, title, id string) ([]source.MediaItem, error) {
	if strings.TrimSpace(title) == "" || id == "" {
		return nil, errors.New("choose a recording title and identifier")
	}
	result, err := c.query(ctx, url.Values{
		"SearchTerm": {title}, "IncludeItemTypes": {"Audio"}, "Recursive": {"true"},
		"Fields": {"ProviderIds"}, "Limit": {"100"}, "EnableTotalRecordCount": {"false"},
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(c.items(result.Items), func(item source.MediaItem) bool {
		return !c.owns(item) || item.Kind != source.MediaTrack || !strings.EqualFold(item.RecordingID, id)
	}), nil
}

func (c *Client) Browse(ctx context.Context, query string) ([]source.MediaItem, error) {
	return c.search(ctx, query, "Audio,MusicArtist,MusicAlbum")
}

func (c *Client) search(ctx context.Context, query, types string) ([]source.MediaItem, error) {
	result, err := c.query(ctx, url.Values{
		"SearchTerm": {query}, "IncludeItemTypes": {types}, "Recursive": {"true"}, "Limit": {"100"}, "EnableTotalRecordCount": {"false"},
	})
	return c.items(result.Items), err
}

func (c *Client) sourceID() string {
	if c.libraryID != "" {
		return c.libraryID
	}
	return strings.ToLower(c.username)
}
func (c *Client) Owns(item source.MediaItem) bool { return c.owns(item) }
func (c *Client) owns(item source.MediaItem) bool {
	return c != nil && item.Ref.Source.Kind == source.KindJellyfin && item.Ref.Source.URI == c.base &&
		item.Ref.Source.ID == c.sourceID() && itemID.MatchString(item.Ref.ID)
}

func (c *Client) Children(ctx context.Context, entry source.MediaItem) ([]source.MediaItem, error) {
	if !c.owns(entry) {
		return nil, errors.New("item requires its configured Jellyfin account")
	}
	params := url.Values{"Limit": {"200"}, "SortBy": {"SortName"}, "SortOrder": {"Ascending"}, "Recursive": {"true"}}
	switch entry.Kind {
	case source.MediaArtist:
		params.Set("IncludeItemTypes", "MusicAlbum")
		params.Set("AlbumArtistIds", entry.Ref.ID)
	case source.MediaAlbum:
		params.Set("IncludeItemTypes", "Audio")
		params.Set("ParentId", entry.Ref.ID)
	default:
		return nil, errors.New("choose a Jellyfin artist or album")
	}
	var items []source.MediaItem
	for offset := 0; offset < 1000; {
		params.Set("StartIndex", strconv.Itoa(offset))
		result, err := c.query(ctx, params)
		if err != nil {
			return nil, err
		}
		items = append(items, c.items(result.Items)...)
		offset += len(result.Items)
		if len(result.Items) == 0 || (result.TotalRecordCount > 0 && offset >= result.TotalRecordCount) || (result.TotalRecordCount == 0 && len(result.Items) < 200) {
			if entry.Kind == source.MediaAlbum {
				slices.SortStableFunc(items, func(a, b source.MediaItem) int {
					if order := cmp.Compare(max(1, a.DiscNumber), max(1, b.DiscNumber)); order != 0 {
						return order
					}
					return cmp.Compare(a.TrackNumber, b.TrackNumber)
				})
			}
			return items, nil
		}
	}
	return nil, errors.New("Jellyfin selection exceeds 1000 items")
}

func (c *Client) StreamTarget(item source.MediaItem) (string, error) {
	if !c.owns(item) || item.Kind != source.MediaTrack {
		return "", errors.New("track requires its configured Jellyfin account")
	}
	return c.base + "/Audio/" + item.Ref.ID + "/stream?Static=true", nil
}

func (c *Client) PlaybackURL(item source.MediaItem) (string, error) {
	target, err := c.StreamTarget(item)
	if err != nil {
		return "", err
	}
	return c.relay.AuthorizedAddress(target, c.base, func(req *http.Request) error {
		login, err := c.authenticate(req.Context())
		if err == nil {
			req.Header.Set("Authorization", c.authorization(login.AccessToken))
		}
		return err
	})
}

// StreamFailureStatus reports the most recent upstream error for the current relay route.
func (c *Client) StreamFailureStatus() int {
	if c == nil {
		return 0
	}
	return c.relay.FailureStatus()
}
