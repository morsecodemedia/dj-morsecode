package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/m3u"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type stationFeed struct {
	origin    string
	proposals []radio.StationProposal
}

func readStationFeed(location string) (stationFeed, error) {
	return readStationFeedContext(context.Background(), location)
}

func readStationFeedContext(ctx context.Context, location string) (stationFeed, error) {
	var body io.ReadCloser
	var origin string
	var base *url.URL
	if address, err := remote.URL(location, nil); err == nil {
		client := remote.Client(stationProbeTimeout, address.String())
		defer client.CloseIdleConnections()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
		if err != nil {
			return stationFeed{}, err
		}
		res, err := client.Do(req)
		if err != nil {
			return stationFeed{}, err
		}
		body = res.Body
		defer body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return stationFeed{}, fmt.Errorf("feed returned HTTP %d", res.StatusCode)
		}
		origin = address.String()
		base = res.Request.URL
	} else {
		path, err := filepath.Abs(location)
		if err != nil {
			return stationFeed{}, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return stationFeed{}, err
		}
		if !info.Mode().IsRegular() {
			return stationFeed{}, fmt.Errorf("playlist must be a regular file")
		}
		file, err := os.Open(path)
		if err != nil {
			return stationFeed{}, err
		}
		body = file
		defer body.Close()
		origin = path
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return stationFeed{}, err
	}
	if len(data) > limit {
		return stationFeed{}, fmt.Errorf("playlist exceeds %d MiB", limit>>20)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	for line := range bytes.SplitSeq(data, []byte{'\n'}) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("#EXT-X-")) {
			return stationFeed{}, fmt.Errorf("HLS manifest contains stream segments; add its URL as one station")
		}
	}
	entries, err := m3u.Parse(bytes.NewReader(data), source.Source{Kind: source.KindM3U, URI: origin})
	if err != nil {
		return stationFeed{}, err
	}
	proposals := m3u.StationProposals(entries)
	for i := range proposals {
		if base != nil {
			if ref, err := url.Parse(proposals[i].StreamURL); err == nil {
				proposals[i].StreamURL = base.ResolveReference(ref).String()
			}
		}
	}
	return stationFeed{origin: origin, proposals: proposals}, nil
}

func refreshStations(location string, input io.Reader, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	feed, err := readStationFeed(location)
	if err != nil {
		return err
	}
	upserts, missing := reviewStationFeed(feed, catalog.Stations(), out)
	if len(upserts)+len(missing) == 0 {
		fmt.Fprintln(out, "No catalog changes.")
		return nil
	}
	fmt.Fprintln(out, "Enter s to save changes and keep missing stations, p to save and remove missing stations, or Enter to discard.")
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return scanner.Err()
	}
	var removals []string
	switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
	case "":
		return nil
	case "s":
	case "p":
		removals = missing
	default:
		return fmt.Errorf("expected s, p, or Enter")
	}
	if len(upserts)+len(removals) == 0 {
		fmt.Fprintln(out, "No catalog changes saved.")
		return nil
	}
	if err := catalog.RefreshFeed(feed.origin, upserts, removals); err != nil {
		return err
	}
	fmt.Fprintf(out, "Saved %d added or updated stations and removed %d missing stations. Relaunch to apply changes.\n", len(upserts), len(removals))
	return nil
}

func reviewStationFeed(feed stationFeed, stations []radio.Station, out io.Writer) ([]radio.Station, []string) {
	byURL := make(map[string]radio.Station)
	byName := make(map[string][]radio.Station)
	byItemID := make(map[string][]radio.Station)
	ids := make(map[string]bool)
	var existing []radio.Station
	for _, station := range stations {
		ids[station.ID] = true
		if stream, err := radio.ParseStreamURL(station.StreamURL); err == nil {
			byURL[stream.String()] = station
		}
		if station.ImportedFrom == feed.origin {
			existing = append(existing, station)
			name := strings.ToLower(cleanStationName(station.Name))
			byName[name] = append(byName[name], station)
			byItemID[station.FeedItemID] = append(byItemID[station.FeedItemID], station)
		}
	}
	type item struct{ name, address, feedID string }
	var items []item
	seen := make(map[string]bool)
	names := make(map[string]int)
	itemIDs := make(map[string]int)
	matched := make(map[string]bool)
	for _, proposal := range feed.proposals {
		stream, err := radio.ParseStreamURL(proposal.StreamURL)
		if err != nil || seen[stream.String()] {
			fmt.Fprintf(out, "Skipped invalid or duplicate stream %q\n", proposal.StreamURL)
			continue
		}
		address := stream.String()
		seen[address] = true
		name := cleanStationName(proposal.Name)
		if name == "" {
			name = stream.Hostname()
		}
		if match, ok := byURL[address]; ok && match.ImportedFrom == feed.origin {
			matched[match.ID] = true
		}
		names[strings.ToLower(name)]++
		itemIDs[proposal.Source.ID]++
		items = append(items, item{name, address, proposal.Source.ID})
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "No valid station URLs found. Existing stations were kept.")
		return nil, nil
	}
	var updates []radio.Station
	for _, item := range items {
		station, found := byURL[item.address]
		if found && station.ImportedFrom != feed.origin {
			fmt.Fprintf(out, "Skipped existing stream %q\n", item.address)
			continue
		}
		if !found && item.feedID != "" && itemIDs[item.feedID] == 1 {
			if same := byItemID[item.feedID]; len(same) == 1 && !matched[same[0].ID] {
				station, found = same[0], true
			}
		}
		if !found {
			name := strings.ToLower(item.name)
			if same := byName[name]; names[name] == 1 && len(same) == 1 && !matched[same[0].ID] {
				station, found = same[0], true
			}
		}
		if !found {
			id := nextStationID(item.name, ids)
			ids[id] = true
			updates = append(updates, radio.Station{ID: id, Name: item.name, StreamURL: item.address, ImportedFrom: feed.origin, FeedItemID: item.feedID})
			fmt.Fprintf(out, "Added %q [%s]\n  Stream %q\n", item.name, id, item.address)
			continue
		}
		matched[station.ID] = true
		feedID := station.FeedItemID
		if item.feedID != "" && itemIDs[item.feedID] == 1 {
			feedID = item.feedID
		}
		if station.Name != item.name || station.StreamURL != item.address || station.FeedItemID != feedID {
			fmt.Fprintf(out, "Changed %q to %q [%s]\n  Previous stream %q\n  Next stream %q\n", station.Name, item.name, station.ID, station.StreamURL, item.address)
			station.Name, station.StreamURL, station.FeedItemID = item.name, item.address, feedID
			updates = append(updates, station)
		}
	}
	var missing []string
	for _, station := range existing {
		if !matched[station.ID] {
			fmt.Fprintf(out, "Missing %q [%s]\n", station.Name, station.ID)
			missing = append(missing, station.ID)
		}
	}
	return updates, missing
}
