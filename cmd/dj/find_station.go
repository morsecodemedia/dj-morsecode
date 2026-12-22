package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
	ID       string `json:"stationuuid"`
	Name     string
	URL      string
	Homepage string
	Country  string
	Tags     string
	Codec    string
	Bitrate  int
	Source   string `json:"-"`
	Origin   string `json:"-"`
}

func (s directoryStation) details() string {
	var details []string
	for _, value := range []string{s.Country, s.Tags, s.Codec} {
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

var stationDirectories = []directoryProvider{
	{"radio-browser", "Radio Browser", "https://www.radio-browser.info/", []string{"name", "genre", "country"}, searchRadioBrowser},
	{"xiph", "Icecast / Xiph", "https://dir.xiph.org/", []string{"name", "genre"}, searchXiphDirectory},
}

func (p directoryProvider) search(ctx context.Context, field, query string) (directoryResults, error) {
	if !slices.Contains(p.Fields, field) || strings.TrimSpace(query) == "" {
		return directoryResults{}, fmt.Errorf("%s needs a search term and one of these fields: %s", p.Name, strings.Join(p.Fields, ", "))
	}
	results, err := p.Search(ctx, field, strings.TrimSpace(query))
	for i := range results.Stations {
		results.Stations[i].Source = p.Name
		results.Stations[i].Origin = p.Origin
	}
	return results, err
}

func searchRadioBrowser(ctx context.Context, field, query string) (directoryResults, error) {
	key := map[string]string{"name": "name", "genre": "tag", "country": "country"}[field]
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
		return fmt.Errorf("unknown station directory %q. Choose radio-browser or xiph", directory)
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
		fmt.Fprintf(out, "%2d  %s  %s\n", i+1, ui.PlainLine(station.Name), station.details())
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
	selected := results[index-1]
	return reviewStationImport(selected.URL, selected.Homepage, scanner, out, &selected)
}
