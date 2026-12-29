package main

import (
	"cmp"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"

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

func reportStationMaintenance(out io.Writer, now time.Time) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	type row struct {
		id                                   string
		failures, dropouts, recovered, hosts int
	}
	var rows []row
	for _, station := range catalog.Stations() {
		hosts := make(map[string]bool)
		for _, address := range station.Endpoints(radio.StreamPreference{}) {
			if u, err := url.Parse(address); err == nil && u.Hostname() != "" {
				hosts[strings.ToLower(u.Hostname())] = true
			}
		}
		r := row{id: station.ID, hosts: len(hosts)}
		for _, endpoint := range sink.EndpointHealthTrends(station.ID, now, []time.Duration{7 * 24 * time.Hour}) {
			stats := endpoint.Windows[0]
			r.failures += stats.Failed
			r.dropouts += stats.Dropouts
			r.recovered += stats.Recovered
		}
		if r.failures+r.dropouts >= 2 {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(min(a.hosts, 2), min(b.hosts, 2)), cmp.Compare(b.failures+b.dropouts, a.failures+a.dropouts), strings.Compare(a.id, b.id))
	})
	for _, r := range rows {
		if _, err := fmt.Fprintf(out, "%s · %d endpoint hosts · %d failed starts · %d interruptions · %d recovered starts\n", r.id, r.hosts, r.failures, r.dropouts, r.recovered); err != nil {
			return err
		}
	}
	if len(rows) == 0 {
		_, err = fmt.Fprintln(out, "No stations have repeated endpoint failures in the last seven days.")
	}
	return err
}
