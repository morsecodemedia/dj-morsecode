package navidrome

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Client struct {
	base      string
	libraryID string
	key       string
	upstream  *http.Client
	address   string
	route     string
}

func Open(address, key string) (*Client, func(), error) { return OpenNamed("", address, key) }

func OpenNamed(id, address, key string) (*Client, func(), error) {
	if address == "" && key == "" {
		return nil, func() {}, nil
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || key == "" {
		return nil, nil, errors.New("set a valid Navidrome URL and API key")
	}
	if parsed.Scheme == "http" && parsed.Hostname() != "localhost" &&
		(net.ParseIP(parsed.Hostname()) == nil || !net.ParseIP(parsed.Hostname()).IsLoopback()) {
		return nil, nil, errors.New("use HTTPS for a remote Navidrome server")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 10 * time.Second
	transport.Proxy = nil
	client := &Client{
		base: strings.TrimRight(parsed.String(), "/"), libraryID: id, key: key, route: "/" + rand.Text() + "/",
		upstream: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	client.address = "http://" + listener.Addr().String()
	server := &http.Server{Handler: http.HandlerFunc(client.serveStream), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	return client, func() { _ = server.Close(); transport.CloseIdleConnections() }, nil
}

func (c *Client) request(ctx context.Context, endpoint string, values url.Values) (*http.Request, error) {
	values.Set("apiKey", c.key)
	values.Set("v", "1.16.1")
	values.Set("c", "DJ MorseCode")
	values.Set("f", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/rest/"+endpoint+"?"+values.Encode(), nil)
	if err == nil {
		req.Header.Set("User-Agent", "DJ-MorseCode/1.0")
	}
	return req, err
}

type catalogEntry struct {
	Duration                       int
	Genre                          string
	ID, Name, Artist, Album, Title string
	MusicBrainzID, MediaType       string
	AlbumID, DisplayAlbumArtist    string
	DiscNumber                     int
	Track                          int
}

type catalogResponse struct {
	Response struct {
		Status     string
		ScanStatus struct {
			Scanning    bool
			LastScan    time.Time
			Count       int
			FolderCount int
			Error       string
		}
		Search struct {
			Songs   []catalogEntry `json:"song"`
			Artists []catalogEntry `json:"artist"`
			Albums  []catalogEntry `json:"album"`
		} `json:"searchResult3"`
		Artist struct {
			Albums []catalogEntry `json:"album"`
		}
		Album struct {
			Songs []catalogEntry `json:"song"`
		}
	} `json:"subsonic-response"`
}

func (c *Client) catalog(ctx context.Context, endpoint string, params url.Values) (catalogResponse, error) {
	var result catalogResponse
	req, err := c.request(ctx, endpoint, params)
	if err != nil {
		return result, errors.New("could not build Navidrome request")
	}
	resp, err := remote.WithBudget(c.upstream, "navidrome").Do(req)
	if err != nil {
		return result, errors.New("could not reach Navidrome")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("Navidrome returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&result); err != nil {
		return result, errors.New("invalid Navidrome response")
	}
	if result.Response.Status != "ok" {
		return result, errors.New("Navidrome rejected the request. Check the server and API key.")
	}
	return result, nil
}

func (c *Client) items(entries []catalogEntry, kind source.MediaKind) []source.MediaItem {
	var items []source.MediaItem
	for _, entry := range entries {
		name := entry.Title
		if name == "" {
			name = entry.Name
		}
		if entry.ID == "" || name == "" {
			continue
		}
		var recordingID string
		if kind == source.MediaTrack && entry.MediaType == "song" {
			recordingID = strings.ToLower(entry.MusicBrainzID)
		}
		items = append(items, source.MediaItem{Kind: kind, Artist: entry.Artist, Title: name, Album: entry.Album, Genre: entry.Genre, Duration: time.Duration(max(0, min(entry.Duration, 100000000))) * time.Second, DiscNumber: entry.DiscNumber, TrackNumber: entry.Track, Ref: source.ItemRef{
			Source: source.Source{Kind: source.KindNavidrome, ID: c.libraryID, URI: c.base}, ID: entry.ID, Name: name,
		}, RecordingID: recordingID, AlbumID: entry.AlbumID, AlbumArtist: entry.DisplayAlbumArtist})
	}
	return items
}

// CatalogRevision returns a token for a completed Navidrome library scan.
func (c *Client) CatalogRevision(ctx context.Context) string {
	result, err := c.catalog(ctx, "getScanStatus", url.Values{})
	scan := result.Response.ScanStatus
	if err != nil || scan.Scanning || scan.LastScan.IsZero() || scan.Error != "" {
		return ""
	}
	return fmt.Sprintf("%s/%d/%d", scan.LastScan.UTC().Format(time.RFC3339Nano), scan.Count, scan.FolderCount)
}

func (c *Client) CatalogSource() source.Source {
	return source.Source{Kind: source.KindNavidrome, ID: c.libraryID, URI: c.base}
}

func (c *Client) CatalogTrackPage(ctx context.Context, offset, limit int) ([]source.MediaItem, int, error) {
	result, err := c.catalog(ctx, "search3", url.Values{"query": {""}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {strconv.Itoa(limit)}, "songOffset": {strconv.Itoa(offset)}})
	if err != nil {
		return nil, 0, err
	}
	page := result.Response.Search.Songs
	return c.items(page, source.MediaTrack), len(page), nil
}

func (c *Client) Search(ctx context.Context, query string) ([]source.MediaItem, error) {
	result, err := c.catalog(ctx, "search3", url.Values{"query": {query}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {"50"}})
	return c.items(result.Response.Search.Songs, source.MediaTrack), err
}

// FindRecording uses Navidrome's MusicBrainz search and checks the returned
// OpenSubsonic song identifiers before returning a copy.
func (c *Client) FindRecording(ctx context.Context, _ string, id string) ([]source.MediaItem, error) {
	if id == "" {
		return nil, errors.New("choose a recording identifier")
	}
	items, err := c.Search(ctx, id)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(item source.MediaItem) bool {
		return !c.Owns(item) || item.Kind != source.MediaTrack || !strings.EqualFold(item.RecordingID, id)
	}), nil
}

func (c *Client) Browse(ctx context.Context, query string) ([]source.MediaItem, error) {
	result, err := c.catalog(ctx, "search3", url.Values{"query": {query}, "artistCount": {"12"}, "albumCount": {"12"}, "songCount": {"50"}})
	items := c.items(result.Response.Search.Songs, source.MediaTrack)
	items = append(items, c.items(result.Response.Search.Artists, source.MediaArtist)...)
	return append(items, c.items(result.Response.Search.Albums, source.MediaAlbum)...), err
}

func (c *Client) Children(ctx context.Context, item source.MediaItem) ([]source.MediaItem, error) {
	if !c.Owns(item) {
		return nil, errors.New("item requires its configured Navidrome library")
	}
	params := url.Values{"id": {item.Ref.ID}}
	switch item.Kind {
	case source.MediaArtist:
		result, err := c.catalog(ctx, "getArtist", params)
		return c.items(result.Response.Artist.Albums, source.MediaAlbum), err
	case source.MediaAlbum:
		result, err := c.catalog(ctx, "getAlbum", params)
		tracks := c.items(result.Response.Album.Songs, source.MediaTrack)
		slices.SortStableFunc(tracks, func(a, b source.MediaItem) int {
			if order := cmp.Compare(max(1, a.DiscNumber), max(1, b.DiscNumber)); order != 0 {
				return order
			}
			return cmp.Compare(a.TrackNumber, b.TrackNumber)
		})
		return tracks, err
	}
	return nil, errors.New("choose a Navidrome artist or album")
}

func (c *Client) Owns(item source.MediaItem) bool {
	return c != nil && item.Ref.Source.Kind == source.KindNavidrome && item.Ref.Source.URI == c.base && item.Ref.Source.ID == c.libraryID && item.Ref.ID != ""
}

func (c *Client) PlaybackURL(item source.MediaItem) (string, error) {
	if !c.Owns(item) || item.Kind != source.MediaTrack {
		return "", errors.New("track requires its configured Navidrome server")
	}
	return c.address + c.route + "stream?id=" + url.QueryEscape(item.Ref.ID), nil
}

func (c *Client) serveStream(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != c.route+"stream" || (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.URL.Query().Get("id") == "" {
		http.NotFound(w, r)
		return
	}
	req, err := c.request(r.Context(), "stream", url.Values{"id": {r.URL.Query().Get("id")}})
	if err != nil {
		http.Error(w, "Invalid stream request", http.StatusBadRequest)
		return
	}
	req.Method = r.Method
	req.Header.Set("Range", r.Header.Get("Range"))
	resp, err := c.upstream.Do(req)
	if err != nil {
		http.Error(w, "Navidrome unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		http.Error(w, "Navidrome rejected the stream", http.StatusBadGateway)
		return
	}
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable && !remote.IsMediaEnclosureType(resp.Header.Get("Content-Type"), false) {
		http.Error(w, "Navidrome did not return a direct audio stream", http.StatusBadGateway)
		return
	}
	for _, header := range []string{"Accept-Ranges", "Content-Type", "Content-Length", "Content-Range"} {
		if value := resp.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}
