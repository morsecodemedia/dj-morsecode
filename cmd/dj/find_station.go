package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type directoryStation struct {
	ID       string `json:"stationuuid"`
	Name     string
	URL      string
	Homepage string
	Country  string
	Tags     string
}

func findStation(field, query string, input io.Reader, out io.Writer) error {
	key := map[string]string{"name": "name", "genre": "tag", "country": "country"}[field]
	if key == "" || strings.TrimSpace(query) == "" {
		return fmt.Errorf("find-station needs name, genre, or country and a search term")
	}
	params := url.Values{key: {query}, "hidebroken": {"true"}, "limit": {"20"}, "order": {"votes"}, "reverse": {"true"}}
	req, err := http.NewRequest(http.MethodGet, "https://all.api.radio-browser.info/json/stations/search?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "DJ-MorseCode/1.0 (https://github.com/morsecodemedia/dj-morsecode)")
	client := &http.Client{Timeout: stationProbeTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Radio Browser returned HTTP %d", resp.StatusCode)
	}
	var results []directoryStation
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&results); err != nil {
		return err
	}
	if len(results) == 0 {
		_, err := fmt.Fprintln(out, "No stations found.")
		return err
	}
	for i, station := range results {
		fmt.Fprintf(out, "%2d  %s  %s  %s\n", i+1, ui.PlainLine(station.Name), ui.PlainLine(station.Country), ui.PlainLine(station.Tags))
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
