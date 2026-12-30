package main

import (
	"context"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"io"
	"maps"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type stationProbe struct {
	Header            http.Header
	FinalURL          string
	Status            int
	Redirects         int
	PermanentRedirect bool
}

func probeStationStream(client *http.Client, address string) (stationProbe, error) {
	return probeStationStreamContext(context.Background(), client, address)
}

func probeStationStreamContext(ctx context.Context, client *http.Client, address string) (stationProbe, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return stationProbe{}, err
	}
	request.Header.Set("Icy-MetaData", "1")
	response, err := client.Do(request)
	if err != nil {
		return stationProbe{}, err
	}
	defer response.Body.Close()
	result := stationProbe{Header: response.Header, FinalURL: response.Request.URL.String(), Status: response.StatusCode}
	for previous := response.Request.Response; previous != nil; previous = previous.Request.Response {
		result.Redirects++
		result.PermanentRedirect = result.PermanentRedirect || previous.StatusCode == http.StatusMovedPermanently || previous.StatusCode == http.StatusPermanentRedirect
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return result, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return result, nil
}

func auditStationCatalog(id string, out io.Writer, audio bool) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	if id != "" {
		index := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == id })
		if index < 0 {
			return fmt.Errorf("unknown station ID %q", id)
		}
		stations = stations[index : index+1]
	}
	if !audio {
		return auditStations(stations, out)
	}
	mpv, err := exec.LookPath("mpv")
	if err != nil {
		return err
	}
	return auditEndpoints(stations, out, func(address string) bool { return verifyStationAudio(mpv, address) })
}

func verifyStationAudio(mpv, address string) bool {
	if _, err := remote.URL(address, nil); err != nil {
		return false
	}
	return verifyMediaAudio(mpv, address)
}

func verifyMediaAudio(mpv, address string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, mpv, "--no-config", "--no-video", "--no-ytdl", "--load-unsafe-playlists=no", "--tls-verify=yes",
		"--ao=null", "--length=1", "--msg-level=all=error,statusline=status", "--term-status-msg=DJ_AUDIO ${=time-pos}",
		"--", address).Output()
	return err == nil && strings.Contains(string(output), "DJ_AUDIO 0.")
}

func auditStations(stations []radio.Station, out io.Writer) error {
	return auditEndpoints(stations, out, nil)
}

func auditEndpoints(stations []radio.Station, out io.Writer, audio func(string) bool) error {
	report, groups := inspectStationEndpoints(context.Background(), stations, audio)
	if len(report) == 0 {
		_, err := fmt.Fprintln(out, "No configured station endpoints.")
		return err
	}
	for _, group := range groups {
		report = append(report, fmt.Sprintf("Review %s %q  %s", group.Reason, group.Address, strings.Join(group.IDs, ", ")))
	}
	_, err := fmt.Fprintln(out, strings.Join(report, "\n"))
	return err
}

func inspectStationEndpoints(ctx context.Context, stations []radio.Station, audio func(string) bool) ([]string, []stationDuplicateGroup) {
	type endpoint struct{ stationID, address string }
	var endpoints []endpoint
	for _, station := range stations {
		for _, address := range station.Endpoints(radio.StreamPreference{}) {
			endpoints = append(endpoints, endpoint{station.ID, address})
		}
	}
	report := make([]string, len(endpoints))
	finalURLs := make([]string, len(endpoints))
	redirected := make([]bool, len(endpoints))
	work := make(chan int)
	var workers sync.WaitGroup
	for range min(8, len(endpoints)) {
		workers.Go(func() {
			for index := range work {
				endpoint := endpoints[index]
				client := remote.Client(stationProbeTimeout, endpoint.address)
				probe, err := probeStationStreamContext(ctx, client, endpoint.address)
				client.CloseIdleConnections()
				line := fmt.Sprintf("%s  %q", endpoint.stationID, endpoint.address)
				if err == nil {
					finalURLs[index] = probe.FinalURL
					redirected[index] = probe.Redirects > 0
				}
				if probe.Redirects > 0 {
					line += fmt.Sprintf(" → %q (redirect count %d)", probe.FinalURL, probe.Redirects)
				}
				if err != nil {
					line += fmt.Sprintf("  FAILED (%q)", err.Error())
				} else {
					line += fmt.Sprintf("  reachable (HTTP %d, %q)", probe.Status, probe.Header.Get("Content-Type"))
				}
				if audio != nil {
					if audio(endpoint.address) {
						line += "  audio verified"
					} else {
						line += "  audio unverified"
					}
				}
				report[index] = line
			}
		})
	}
send:
	for index := range endpoints {
		select {
		case work <- index:
		case <-ctx.Done():
			break send
		}
	}
	close(work)
	workers.Wait()
	configured, resolved := make(map[string]map[string]bool), make(map[string]map[string]bool)
	redirectedTo := make(map[string]bool)
	for i, endpoint := range endpoints {
		addAuditMatch(configured, endpoint.address, endpoint.stationID)
		addAuditMatch(resolved, finalURLs[i], endpoint.stationID)
		if redirected[i] {
			if url, err := radio.ParseStreamURL(finalURLs[i]); err == nil {
				redirectedTo[url.String()] = true
			}
		}
	}
	groups := auditDuplicateGroups(configured, "shared configured URL")
	for _, address := range slices.Sorted(maps.Keys(redirectedTo)) {
		if ids := resolved[address]; len(ids) > 1 {
			groups = append(groups, stationDuplicateGroup{Reason: "shared redirect destination", Address: address, IDs: slices.Sorted(maps.Keys(ids))})
		}
	}
	return report, groups
}

type stationDuplicateGroup struct {
	Reason, Address string
	IDs             []string
}

func auditDuplicateGroups(matches map[string]map[string]bool, reason string) []stationDuplicateGroup {
	var groups []stationDuplicateGroup
	for _, address := range slices.Sorted(maps.Keys(matches)) {
		if ids := matches[address]; len(ids) > 1 {
			groups = append(groups, stationDuplicateGroup{Reason: reason, Address: address, IDs: slices.Sorted(maps.Keys(ids))})
		}
	}
	return groups
}

func addAuditMatch(groups map[string]map[string]bool, address, id string) {
	parsed, err := radio.ParseStreamURL(address)
	if err != nil {
		return
	}
	key := parsed.String()
	if groups[key] == nil {
		groups[key] = make(map[string]bool)
	}
	groups[key][id] = true
}
