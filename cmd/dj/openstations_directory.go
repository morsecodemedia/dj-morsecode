package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const openStationsFeed = "https://niftyopen.github.io/OpenStations/stations.json"

func searchOpenStations(ctx context.Context, field, query string) (directoryResults, error) {
	client := remote.Client(stationProbeTimeout, "")
	defer client.CloseIdleConnections()
	return findOpenStations(ctx, client, openStationsFeed, field, query)
}

func findOpenStations(ctx context.Context, client *http.Client, feed, field, query string) (directoryResults, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return directoryResults{}, err
	}
	req.Header.Set("User-Agent", directoryUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return directoryResults{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return directoryResults{}, fmt.Errorf("OpenStations returned HTTP %d", resp.StatusCode)
	}
	body, err := remote.ReadLimit(resp.Body, 2<<20)
	if err != nil {
		return directoryResults{}, err
	}
	var feedData struct {
		Stations []struct {
			ID, Name, StreamURL, Homepage, Country, Genre, Codec string
			Bitrate                                              int
			Restricted, Offline                                  bool
		}
	}
	if err := json.Unmarshal(body, &feedData); err != nil {
		return directoryResults{}, err
	}
	var stations []directoryStation
	for _, entry := range feedData.Stations {
		address, err := remote.URL(entry.StreamURL, nil)
		name := cleanStationName(entry.Name)
		if err != nil || name == "" || entry.Restricted || entry.Offline {
			continue
		}
		// The upstream data license covers listings. SomaFM restricts use of
		// its streams in third-party applications independently of the feed.
		host := strings.ToLower(strings.TrimSuffix(address.Hostname(), "."))
		if host == "somafm.com" || strings.HasSuffix(host, ".somafm.com") {
			continue
		}
		stations = append(stations, directoryStation{
			ID: entry.ID, Name: name, URL: address.String(), Homepage: entry.Homepage,
			Country: entry.Country, Tags: entry.Genre, Codec: entry.Codec, Bitrate: entry.Bitrate,
		})
	}
	return directoryResults{Stations: filterDirectoryStations(stations, field, query)}, nil
}
