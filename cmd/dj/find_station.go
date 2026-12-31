package main

import (
	"bufio"
	"context"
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

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

const directoryResultLimit = 20

const directoryUserAgent = "DJ-MorseCode/1.0 (https://github.com/morsecodemedia/dj-morsecode)"

type directoryStation struct {
	ID              string `json:"stationuuid"`
	Name            string
	URL             string
	Homepage        string
	Country         string
	CountryCode     string
	Language        string
	Tags            string
	Codec           string
	Bitrate         int
	Source          string   `json:"-"`
	Origin          string   `json:"-"`
	OtherSources    []string `json:"-"`
	SuggestedBackup string   `json:"-"`
}

func withDirectoryBackup(selected directoryStation, results []directoryStation) directoryStation {
	primary, err := remote.URL(selected.URL, nil)
	if err != nil || cleanStationName(selected.Name) == "" {
		return selected
	}
	for _, candidate := range results {
		if !strings.EqualFold(cleanStationName(candidate.Name), cleanStationName(selected.Name)) {
			continue
		}
		backup, err := remote.URL(candidate.URL, nil)
		if err == nil && strings.EqualFold(backup.Hostname(), primary.Hostname()) &&
			directoryStreamKey(backup.String()) != directoryStreamKey(primary.String()) && isPublicStationHost(backup.Hostname()) {
			selected.SuggestedBackup = backup.String()
			break
		}
	}
	return selected
}

func isPublicStationHost(host string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), stationProbeTimeout)
	defer cancel()
	return remote.CheckPublicHost(ctx, host) == nil
}

func (s directoryStation) sources() string {
	return strings.Join(append([]string{s.Source}, s.OtherSources...), ", ")
}

func (s directoryStation) resultDetails() string {
	values := []string{s.sources(), s.details()}
	if s.Source == "Station homepage" {
		values = append([]string{ui.PlainLine(s.URL)}, values...)
	}
	return strings.Join(slices.DeleteFunc(values, func(s string) bool { return s == "" }), " • ")
}

func (s directoryStation) details() string {
	var details []string
	for _, value := range []string{s.Country, s.Language, s.Tags, s.Codec} {
		if cleaned := ui.PlainLine(value); cleaned != "" {
			details = append(details, cleaned)
		}
	}
	if s.Bitrate > 0 {
		details = append(details, fmt.Sprintf("%d kbps", s.Bitrate))
	}
	return strings.Join(details, " • ")
}

type directoryResults struct {
	Stations []directoryStation
	Notice   string
}

type directoryProvider struct {
	ID, Name, Origin string
	Fields           []string
	Search           func(context.Context, string, string) (directoryResults, error)
}

var radioDirectories = []directoryProvider{
	{"radio-browser", "Radio Browser", "https://www.radio-browser.info/", []string{"name", "genre", "country"}, searchRadioBrowser},
	{"xiph", "Icecast / Xiph", "https://dir.xiph.org/", []string{"name", "genre"}, searchXiphDirectory},
	{"openstations", "OpenStations", "https://github.com/niftyopen/OpenStations", []string{"name", "genre", "country"}, searchOpenStations},
}

var stationDirectories = append(slices.Clone(radioDirectories),
	directoryProvider{"all", "All radio directories", "", []string{"name", "genre", "country"}, searchAllDirectories},
	directoryProvider{"homepage", "Station homepage", "", []string{"url"}, searchStationHomepage},
	directoryProvider{"iprd", "International Public Radio Directory", "https://iprd-org.github.io/iprd/", []string{"name", "genre", "country", "language"}, searchIPRDDirectory},
	directoryProvider{"catalog", "External catalog", "", []string{"location", "name"}, searchExternalCatalog})

func (p directoryProvider) search(ctx context.Context, field, query string) (directoryResults, error) {
	if !slices.Contains(p.Fields, field) || strings.TrimSpace(query) == "" {
		return directoryResults{}, fmt.Errorf("%s needs a search term and one of these fields: %s", p.Name, strings.Join(p.Fields, ", "))
	}
	results, err := p.Search(ctx, field, strings.TrimSpace(query))
	if p.Origin != "" {
		for i := range results.Stations {
			results.Stations[i].Source = p.Name
			results.Stations[i].Origin = p.Origin
		}
	}
	return results, err
}

func searchAllDirectories(ctx context.Context, field, query string) (directoryResults, error) {
	return combineDirectorySearch(ctx, radioDirectories, field, query)
}

func combineDirectorySearch(ctx context.Context, providers []directoryProvider, field, query string) (directoryResults, error) {
	type response struct {
		index int
		directoryResults
		err error
	}
	responses := make(chan response, len(providers))
	count := 0
	for i, provider := range providers {
		if provider.Origin == "" || !slices.Contains(provider.Fields, field) {
			continue
		}
		count++
		go func() {
			result, err := provider.search(ctx, field, query)
			responses <- response{i, result, err}
		}()
	}
	ordered := make([]response, len(providers))
	for range count {
		select {
		case result := <-responses:
			ordered[result.index] = result
		case <-ctx.Done():
			return directoryResults{}, ctx.Err()
		}
	}
	var result directoryResults
	var failures []error
	longest := 0
	for i, response := range ordered {
		if response.err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", providers[i].Name, response.err))
			result.Notice += providers[i].Name + " unavailable. "
		}
		if response.Notice != "" {
			result.Notice += response.Notice + " "
		}
		longest = max(longest, len(response.Stations))
	}
	if count > 0 && len(failures) == count {
		return directoryResults{}, errors.Join(failures...)
	}
	seen := make(map[string]int)
	for row := range longest {
		for _, response := range ordered {
			if row >= len(response.Stations) {
				continue
			}
			station := response.Stations[row]
			key := directoryStreamKey(station.URL)
			if key == "" {
				continue
			}
			if i, ok := seen[key]; ok {
				first := &result.Stations[i]
				if first.Source != station.Source && !slices.Contains(first.OtherSources, station.Source) {
					first.OtherSources = append(first.OtherSources, station.Source)
				}
				continue
			}
			seen[key] = len(result.Stations)
			result.Stations = append(result.Stations, station)
		}
	}
	result.Notice = strings.TrimSpace(result.Notice)
	return result, nil
}

func directoryStreamKey(raw string) string {
	u, err := remote.URL(raw, nil)
	if err != nil {
		return ""
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if port == "80" && u.Scheme == "http" || port == "443" && u.Scheme == "https" {
		port = ""
	}
	u.Host = host
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

func searchRadioBrowser(ctx context.Context, field, query string) (directoryResults, error) {
	key := map[string]string{"name": "name", "genre": "tag", "country": "country"}[field]
	if field == "country" && len(query) == 2 {
		key, query = "countrycode", strings.ToUpper(query)
	}
	params := url.Values{key: {query}, "hidebroken": {"true"}, "limit": {strconv.Itoa(directoryResultLimit)}, "order": {"votes"}, "reverse": {"true"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://all.api.radio-browser.info/json/stations/search?"+params.Encode(), nil)
	if err != nil {
		return directoryResults{}, err
	}
	req.Header.Set("User-Agent", directoryUserAgent)
	client := remote.Client(stationProbeTimeout, "")
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return directoryResults{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return directoryResults{}, fmt.Errorf("Radio Browser returned HTTP %d", resp.StatusCode)
	}
	var results directoryResults
	data, err := remote.ReadLimit(resp.Body, 1<<20)
	if err != nil {
		return directoryResults{}, err
	}
	if err := json.Unmarshal(data, &results.Stations); err != nil {
		return directoryResults{}, err
	}
	return results, nil
}

func findStation(directory, field, query string, input io.Reader, out io.Writer) error {
	i := slices.IndexFunc(stationDirectories, func(p directoryProvider) bool { return p.ID == directory })
	if i < 0 {
		return fmt.Errorf("unknown station directory %q. Choose radio-browser, xiph, openstations, iprd, all, homepage, or catalog", directory)
	}
	provider := stationDirectories[i]
	result, err := provider.search(context.Background(), field, query)
	if err != nil {
		return err
	}
	results := result.Stations
	fmt.Fprintln(out, provider.Name)
	if result.Notice != "" {
		fmt.Fprintln(out, result.Notice)
	}
	if len(results) == 0 {
		_, err := fmt.Fprintln(out, "No stations found.")
		return err
	}
	for i, station := range results {
		fmt.Fprintf(out, "%2d  %s  %s\n", i+1, ui.PlainLine(station.Name), station.resultDetails())
	}
	fmt.Fprintln(out, "Station number to review, or Enter to cancel")
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return scanner.Err()
	}
	choice := strings.TrimSpace(scanner.Text())
	if choice == "" {
		return nil
	}
	index, err := strconv.Atoi(choice)
	if err != nil || index < 1 || index > len(results) {
		return fmt.Errorf("choose a listed station number")
	}
	selected := withDirectoryBackup(results[index-1], results)
	return reviewStationImport(selected.URL, selected.Homepage, scanner, out, &selected)
}
