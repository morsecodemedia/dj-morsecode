package main

import (
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func reportStationEndpointRisks(out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	return writeStationEndpointRisks(catalog.Stations(), out)
}

func writeStationEndpointRisks(stations []radio.Station, out io.Writer) error {
	sorted := slices.Clone(stations)
	slices.SortFunc(sorted, func(a, b radio.Station) int { return strings.Compare(a.ID, b.ID) })
	for _, station := range sorted {
		seen := make(map[string]bool)
		hosts := make(map[string]bool)
		for _, address := range station.Endpoints(radio.StreamPreference{}) {
			u, err := url.Parse(address)
			if err != nil || u.Hostname() == "" {
				continue
			}
			seen[u.String()] = true
			hosts[strings.ToLower(u.Hostname())] = true
		}
		switch {
		case len(seen) < 2:
			if _, err := fmt.Fprintf(out, "%s · single endpoint\n", station.ID); err != nil {
				return err
			}
		case len(hosts) == 1:
			if _, err := fmt.Fprintf(out, "%s · all endpoints share a host\n", station.ID); err != nil {
				return err
			}
		case len(hosts) < len(seen):
			if _, err := fmt.Fprintf(out, "%s · some endpoints share a host\n", station.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
