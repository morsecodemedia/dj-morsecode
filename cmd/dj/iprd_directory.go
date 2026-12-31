package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const iprdFeedURL = "https://iprd-org.github.io/iprd/site_data/metadata/catalog.json"
const iprdFeedLimit = 24 << 20

func searchIPRDDirectory(ctx context.Context, field, query string) (directoryResults, error) {
	var path string
	if root, err := os.UserCacheDir(); err == nil {
		path = filepath.Join(root, "dj-morsecode", "iprd-directory.json")
	}
	client := remote.WithBudget(remote.Client(15*time.Second, ""), "iprd-directory")
	defer client.CloseIdleConnections()
	return findCachedDirectoryStations(ctx, client, iprdFeedURL, path, field, query, "International Public Radio Directory", downloadIPRDDirectory)
}

func downloadIPRDDirectory(ctx context.Context, client *http.Client, feed string) ([]directoryStation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", directoryUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IPRD returned HTTP %d", resp.StatusCode)
	}
	var data struct {
		Version  string
		Stations []struct {
			ID, Name, Country, Website, Source string
			Language                           json.RawMessage
			Genres, Tags                       []string
			Streams                            []struct {
				URL, Format string
				Bitrate     int
			}
		}
	}
	body, err := remote.ReadLimit(resp.Body, iprdFeedLimit)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("read IPRD directory: %w", err)
	}
	if data.Version != "1.0" {
		return nil, fmt.Errorf("unsupported IPRD directory version")
	}
	seen := make(map[string]bool)
	var stations []directoryStation
	for _, station := range data.Stations {
		name := cleanStationName(station.Name)
		if name == "" || station.ID == "" {
			continue
		}
		for _, stream := range station.Streams {
			u, err := remote.URL(stream.URL, nil)
			if err != nil {
				continue
			}
			key := directoryStreamKey(u.String())
			if seen[key] {
				continue
			}
			host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
			// The IPRD listing license does not grant rights to the streams.
			// https://somafm.com/legal/tos.html
			if host == "somafm.com" || strings.HasSuffix(host, ".somafm.com") {
				continue
			}
			seen[key] = true
			stations = append(stations, directoryStation{
				ID: station.ID, Name: name, Country: station.Country, CountryCode: iprdCountryCode(station.Source),
				URL: u.String(), Homepage: station.Website, Language: iprdLanguage(station.Language),
				Tags: strings.Join(slices.Compact(slices.Sorted(slices.Values(slices.Concat(station.Genres, station.Tags)))), ", "), Codec: stream.Format, Bitrate: stream.Bitrate,
			})
			break
		}
	}
	return stations, nil
}

func iprdLanguage(raw json.RawMessage) string {
	var languages []string
	if json.Unmarshal(raw, &languages) == nil {
		return strings.Join(languages, ", ")
	}
	var language string
	_ = json.Unmarshal(raw, &language)
	return language
}

func iprdCountryCode(source string) string {
	prefix, tail, ok := strings.Cut(source, "/")
	code, _, hasFile := strings.Cut(tail, "/")
	if prefix != "streams" || !ok || !hasFile || len(code) != 2 || code[0] < 'a' || code[0] > 'z' ||
		code[1] < 'a' || code[1] > 'z' {
		return ""
	}
	return strings.ToUpper(code)
}
