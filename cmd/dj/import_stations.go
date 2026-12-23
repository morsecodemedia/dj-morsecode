package main

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

var nonStationID = regexp.MustCompile(`[^a-z0-9]+`)

func importStations(path string, input io.Reader, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return fmt.Errorf("open station catalog: %w", err)
	}
	feed, err := readStationFeed(path)
	if err != nil {
		return err
	}

	choices := newStationFeedChoices(feed, catalog.Stations(), out)
	if len(choices) == 0 {
		fmt.Fprintln(out, "No new stations to import.")
		return nil
	}

	fmt.Fprintln(out, "Enter station numbers separated by commas, all, or press Enter to cancel.")
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return scanner.Err()
	}
	line := strings.TrimSpace(scanner.Text())
	if line == "" {
		return nil
	}
	selected := choices
	if !strings.EqualFold(line, "all") {
		selected = nil
		seen := make(map[int]bool)
		for _, token := range strings.Split(line, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(token))
			if err != nil || n < 1 || n > len(choices) {
				return fmt.Errorf("invalid station number %q", token)
			}
			if !seen[n] {
				selected = append(selected, choices[n-1])
				seen[n] = true
			}
		}
	}
	if err := catalog.Add(selected); err != nil {
		return err
	}
	fmt.Fprintf(out, "Saved %d station(s) to %s. Launch DJ MorseCode to tune them.\n", len(selected), catalog.Path())
	return nil
}

func newStationFeedChoices(feed stationFeed, stations []radio.Station, out io.Writer) []radio.Station {
	streams, ids := make(map[string]bool), make(map[string]bool)
	for _, station := range stations {
		ids[station.ID] = true
		if stream, err := radio.ParseStreamURL(station.StreamURL); err == nil {
			streams[stream.String()] = true
		}
	}
	var choices []radio.Station
	for _, proposal := range feed.proposals {
		stream, err := radio.ParseStreamURL(proposal.StreamURL)
		if err != nil {
			fmt.Fprintf(out, "Skipped invalid stream %q\n", proposal.StreamURL)
			continue
		}
		address := stream.String()
		if streams[address] {
			fmt.Fprintf(out, "Skipped duplicate stream %q\n", address)
			continue
		}
		streams[address] = true
		name := cleanStationName(proposal.Name)
		if name == "" {
			name = stream.Hostname()
		}
		id := nextStationID(name, ids)
		ids[id] = true
		choices = append(choices, radio.Station{
			ID: id, Name: name, StreamURL: address, ImportedFrom: feed.origin, FeedItemID: proposal.Source.ID,
		})
		fmt.Fprintf(out, "%d. %s [%s] %q\n", len(choices), name, id, address)
	}
	return choices
}

func cleanStationName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
	return strings.Join(strings.Fields(name), " ")
}

func nextStationID(name string, taken map[string]bool) string {
	base := strings.Trim(nonStationID.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "station"
	}
	id := base
	for suffix := 2; taken[id]; suffix++ {
		id = fmt.Sprintf("%s-%d", base, suffix)
	}
	return id
}
