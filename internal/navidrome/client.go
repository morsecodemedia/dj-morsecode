package navidrome

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Client struct {
	base     string
	key      string
	upstream *http.Client
	address  string
	route    string
}

func Open(address, key string) (*Client, func(), error) {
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
	client := &Client{
		base: strings.TrimRight(parsed.String(), "/"), key: key, route: "/" + rand.Text() + "/",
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

func (c *Client) Search(ctx context.Context, query string) ([]source.MediaItem, error) {
	req, err := c.request(ctx, "search3", url.Values{"query": {query}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {"50"}})
	if err != nil {
		return nil, errors.New("could not build Navidrome search")
	}
	resp, err := c.upstream.Do(req)
	if err != nil {
		return nil, errors.New("could not reach Navidrome")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Navidrome search returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Response struct {
			Status string
			Search struct {
				Songs []struct {
					ID, Artist, Album, Title string
				} `json:"song"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&result); err != nil {
		return nil, errors.New("invalid Navidrome search response")
	}
	if result.Response.Status != "ok" {
		return nil, errors.New("Navidrome rejected the search. Check the server and API key.")
	}
	var items []source.MediaItem
	for _, song := range result.Response.Search.Songs {
		if song.ID == "" || song.Title == "" {
			continue
		}
		items = append(items, source.MediaItem{Kind: source.MediaTrack, Artist: song.Artist, Title: song.Title, Album: song.Album,
			Ref: source.ItemRef{Source: source.Source{Kind: source.KindNavidrome, URI: c.base}, ID: song.ID, Name: song.Title}})
	}
	return items, nil
}

func (c *Client) PlaybackURL(item source.MediaItem) (string, error) {
	if c == nil || item.Kind != source.MediaTrack || item.Ref.Source.Kind != source.KindNavidrome ||
		item.Ref.Source.URI != c.base || item.Ref.ID == "" {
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
