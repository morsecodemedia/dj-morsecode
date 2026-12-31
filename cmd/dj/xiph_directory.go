package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const (
	xiphFeedURL       = "https://dir.xiph.org/yp.xml"
	directoryCacheTTL = time.Hour
	xiphSizeLimit     = 24 << 20
)

type xiphEntry struct {
	Name    string `xml:"server_name"`
	URL     string `xml:"listen_url"`
	Genre   string `xml:"genre"`
	Codec   string `xml:"server_type"`
	Bitrate string `xml:"bitrate"`
}

func searchXiphDirectory(ctx context.Context, field, query string) (directoryResults, error) {
	var path string
	if root, err := os.UserCacheDir(); err == nil {
		path = filepath.Join(root, "dj-morsecode", "xiph-directory.json")
	}
	client := remote.Client(15*time.Second, "")
	defer client.CloseIdleConnections()
	return findXiphStations(ctx, client, xiphFeedURL, path, field, query)
}

func findXiphStations(ctx context.Context, client *http.Client, feed, path, field, query string) (directoryResults, error) {
	return findCachedDirectoryStations(ctx, client, feed, path, field, query, "Icecast / Xiph", downloadXiphDirectory)
}

func findCachedDirectoryStations(ctx context.Context, client *http.Client, feed, path, field, query, name string, download func(context.Context, *http.Client, string) ([]directoryStation, error)) (directoryResults, error) {
	stations, updated := loadDirectoryCache(path)
	var notice string
	age := time.Since(updated)
	if len(stations) == 0 || age < 0 || age >= directoryCacheTTL {
		fresh, err := download(ctx, client, feed)
		if err != nil {
			if ctx.Err() != nil || len(stations) == 0 {
				return directoryResults{}, err
			}
			notice = name + " refresh failed. Showing cached stations."
		} else {
			stations = fresh
			if path != "" && storeDirectoryCache(path, stations) != nil {
				notice = "Could not cache the " + name + " directory."
			}
		}
	}

	return directoryResults{Stations: filterDirectoryStations(stations, field, query), Notice: notice}, nil
}

func filterDirectoryStations(stations []directoryStation, field, query string) []directoryStation {
	query = strings.ToLower(query)
	var exact, partial []directoryStation
	for _, station := range stations {
		value := station.Name
		switch field {
		case "genre":
			value = station.Tags
		case "country":
			value = station.Country
			if len(query) == 2 && station.CountryCode != "" {
				value = station.CountryCode
			}
		case "language":
			value = station.Language
		}
		value = strings.ToLower(value)
		if value == query && len(exact) < directoryResultLimit {
			exact = append(exact, station)
		} else if strings.Contains(value, query) && len(partial) < directoryResultLimit {
			partial = append(partial, station)
		}
	}
	return append(exact, partial[:min(len(partial), directoryResultLimit-len(exact))]...)
}

func downloadXiphDirectory(ctx context.Context, client *http.Client, feed string) ([]directoryStation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", directoryUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Icecast / Xiph returned HTTP %d", resp.StatusCode)
	}
	data, err := remote.ReadLimit(resp.Body, xiphSizeLimit)
	if err != nil {
		return nil, err
	}
	var doc struct {
		XMLName xml.Name    `xml:"directory"`
		Entries []xiphEntry `xml:"entry"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("read Icecast / Xiph directory: %w", err)
	}
	seen := make(map[string]bool)
	var stations []directoryStation
	for _, entry := range doc.Entries {
		name := cleanStationName(entry.Name)
		address, err := remote.URL(entry.URL, nil)
		if err != nil || name == "" || seen[address.String()] {
			continue
		}
		seen[address.String()] = true
		bitrate, _ := strconv.Atoi(strings.TrimSpace(entry.Bitrate))
		if bitrate >= 8000 {
			// Some Xiph listings publish bits per second in the bitrate field.
			bitrate /= 1000
		}
		codec := strings.TrimPrefix(cleanStationName(entry.Codec), "audio/")
		stations = append(stations, directoryStation{
			Name: name, URL: address.String(), Tags: cleanStationName(entry.Genre), Codec: codec, Bitrate: bitrate,
		})
	}
	if len(stations) == 0 {
		return nil, errors.New("Icecast / Xiph returned no usable stations")
	}
	return stations, nil
}

func loadDirectoryCache(path string) ([]directoryStation, time.Time) {
	file, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, time.Time{}
	}
	data, err := remote.ReadLimit(file, xiphSizeLimit)
	if err != nil {
		return nil, time.Time{}
	}
	var stations []directoryStation
	if json.Unmarshal(data, &stations) != nil {
		return nil, time.Time{}
	}
	return stations, info.ModTime()
}

func storeDirectoryCache(path string, stations []directoryStation) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".directory-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(stations)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
