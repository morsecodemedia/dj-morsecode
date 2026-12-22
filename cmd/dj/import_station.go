package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const stationProbeTimeout = 5 * time.Second

func importStation(rawURL string, input io.Reader, out io.Writer) error {
	stream, err := radio.ParseStreamURL(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	address := stream.String()
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return fmt.Errorf("open station catalog: %w", err)
	}

	stations := catalog.Stations()
	ids := make(map[string]bool, len(stations))
	for _, station := range stations {
		ids[station.ID] = true
		if existing, err := radio.ParseStreamURL(station.StreamURL); err == nil && existing.String() == address {
			return fmt.Errorf("stream is already in the catalog as %q (%s)", station.Name, station.ID)
		}
	}

	headers, err := inspectStationStream(address)
	if err != nil {
		fmt.Fprintf(out, "Stream metadata unavailable (%q). You can enter details manually.\n", err.Error())
	}
	declaredName, declaredGenre := headers.Get("Icy-Name"), headers.Get("Icy-Genre")
	name := cleanStationName(declaredName)
	if name == "" {
		name = stream.Hostname()
	}
	proposal := radio.StationProposal{
		Name:      name,
		StreamURL: address,
		Genre:     proposedStationGenre(declaredGenre, stations),
		Source: source.ItemRef{
			Source: source.Source{Kind: source.KindManual, URI: address},
			URI:    address,
		},
	}

	if declaredName != "" {
		fmt.Fprintf(out, "Stream name %q\n", declaredName)
	} else {
		fmt.Fprintln(out, "No stream name reported. Using the hostname.")
	}
	if declaredGenre != "" {
		fmt.Fprintf(out, "Stream genre %q\n", declaredGenre)
	}
	fmt.Fprintf(out, "Stream URL %q\n", proposal.StreamURL)

	scanner := bufio.NewScanner(input)
	for {
		genre := proposal.Genre
		if genre == "" {
			genre = "unspecified"
		}
		fmt.Fprintf(out, "\nProposed station %q (%s)\nGenre %s\n", proposal.Name, nextStationID(proposal.Name, ids), genre)
		fmt.Fprintln(out, "Enter s to save, e to edit, or press Enter to discard.")
		if !scanner.Scan() {
			return scanner.Err()
		}
		switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
		case "":
			return nil
		case "s":
			station := radio.Station{
				ID:           nextStationID(proposal.Name, ids),
				Name:         proposal.Name,
				StreamURL:    proposal.StreamURL,
				Genre:        proposal.Genre,
				ImportedFrom: proposal.Source.URI,
			}
			if err := catalog.Add([]radio.Station{station}); err != nil {
				return err
			}
			fmt.Fprintf(out, "Saved %q to %s. Launch DJ MorseCode to tune it.\n", station.Name, catalog.Path())
			return nil
		case "e":
			fmt.Fprintln(out, "Station name (Enter keeps the current name)")
			if !scanner.Scan() {
				return scanner.Err()
			}
			if name := cleanStationName(scanner.Text()); name != "" {
				proposal.Name = name
			}
			fmt.Fprintln(out, "Genre (Enter keeps the current genre, - clears it)")
			if !scanner.Scan() {
				return scanner.Err()
			}
			switch value := cleanStationName(scanner.Text()); value {
			case "-":
				proposal.Genre = ""
			case "":
			default:
				proposal.Genre = value
				if canonical := catalogGenre(value, stations); canonical != "" {
					proposal.Genre = canonical
				}
			}
		default:
			fmt.Fprintln(out, "Choose s, e, or Enter.")
		}
	}
}

func inspectStationStream(address string) (http.Header, error) {
	client := &http.Client{Timeout: stationProbeTimeout}
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Icy-MetaData", "1")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return response.Header, nil
}

func proposedStationGenre(declared string, stations []radio.Station) string {
	if genre := catalogGenre(declared, stations); genre != "" {
		return genre
	}
	var selected string
	for _, label := range strings.FieldsFunc(declared, func(r rune) bool {
		return r == ',' || r == ';' || r == '/' || r == '|'
	}) {
		genre := catalogGenre(label, stations)
		if genre == "" {
			continue
		}
		if selected != "" && selected != genre {
			return ""
		}
		selected = genre
	}
	return selected
}

func catalogGenre(value string, stations []radio.Station) string {
	value = strings.TrimSpace(value)
	if value != "" {
		for _, station := range stations {
			if genre := strings.TrimSpace(station.Genre); strings.EqualFold(value, genre) {
				return genre
			}
		}
	}
	return ""
}
