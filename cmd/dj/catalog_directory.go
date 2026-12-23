package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

func searchExternalCatalog(ctx context.Context, field string, query string) (directoryResults, error) {
	location, term, _ := strings.Cut(query, " | ")
	if field == "name" {
		location, term = os.Getenv("DJ_MORSECODE_STATION_CATALOG"), query
		if strings.TrimSpace(location) == "" {
			return directoryResults{}, fmt.Errorf("set DJ_MORSECODE_STATION_CATALOG or search by location")
		}
	}
	location = strings.TrimSpace(location)
	catalog, location, err := readExternalCatalog(ctx, location)
	if err != nil {
		return directoryResults{}, err
	}
	var result directoryResults
	for _, station := range catalog.Stations {
		if !matchesDiscovery(term, station.Name, station.ID, station.Genre, strings.Join(station.Tags, " ")) {
			continue
		}
		address, err := remote.URL(station.StreamURL, nil)
		if err != nil || radio.ValidateStation(station) != nil {
			continue
		}
		result.Stations = append(result.Stations, directoryStation{ID: station.ID, Name: station.Name, URL: address.String(), Homepage: station.Homepage,
			Tags: strings.Join(append([]string{station.Genre}, station.Tags...), ", "), Source: "External catalog", Origin: location})
		if len(result.Stations) == directoryResultLimit {
			break
		}
	}
	return result, nil
}

func readExternalCatalog(ctx context.Context, location string) (portableCatalog, string, error) {
	var data []byte
	if address, err := remote.URL(location, nil); err == nil {
		location = address.String()
		client := remote.Client(stationProbeTimeout, "")
		defer client.CloseIdleConnections()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
		if err != nil {
			return portableCatalog{}, "", err
		}
		res, err := client.Do(req)
		if err != nil {
			return portableCatalog{}, "", err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return portableCatalog{}, "", fmt.Errorf("catalog returned HTTP %d", res.StatusCode)
		}
		data, err = remote.ReadLimit(res.Body, 8<<20)
		if err != nil {
			return portableCatalog{}, "", err
		}
	} else {
		absolute, err := filepath.Abs(location)
		if err != nil {
			return portableCatalog{}, "", err
		}
		location = absolute
		info, err := os.Stat(location)
		if err != nil {
			return portableCatalog{}, "", err
		}
		if !info.Mode().IsRegular() {
			return portableCatalog{}, "", fmt.Errorf("catalog must be a regular JSON file")
		}
		file, err := os.Open(location)
		if err != nil {
			return portableCatalog{}, "", err
		}
		defer file.Close()
		data, err = remote.ReadLimit(file, 8<<20)
		if err != nil {
			return portableCatalog{}, "", err
		}
	}
	var catalog portableCatalog
	if err := json.Unmarshal(data, &catalog); err != nil || catalog.Version != 1 {
		return portableCatalog{}, "", fmt.Errorf("expected a version 1 portable station catalog")
	}
	return catalog, location, nil
}
