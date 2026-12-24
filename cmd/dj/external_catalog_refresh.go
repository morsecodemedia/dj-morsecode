package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const externalFeedPrefix = "portable:"

func externalCatalogListPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "external-catalogs.json"), err
}

func readExternalCatalogList() ([]string, error) {
	path, err := externalCatalogListPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []string
	err = json.Unmarshal(data, &items)
	return items, err
}

func rememberExternalCatalog(location string) error {
	path, err := externalCatalogListPath()
	if err != nil {
		return err
	}
	items, err := readExternalCatalogList()
	if err != nil {
		return err
	}
	if slices.Contains(items, location) {
		return nil
	}
	items = append(items, location)
	slices.Sort(items)
	return saveStateJSON(path, items)
}

func planExternalCatalog(ctx context.Context, location string) (*stationFeedRefresh, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	incoming, location, err := readExternalCatalog(ctx, location)
	if err != nil {
		return nil, err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return nil, err
	}
	path, err := catalogBaselinePath(location)
	if err != nil {
		return nil, err
	}
	baseline, err := readOptionalJSON[catalogBaseline](path)
	if err != nil {
		return nil, err
	}
	if baseline == nil {
		baseline = make(catalogBaseline)
	}
	plan := &stationFeedRefresh{Catalog: catalog, Origin: location, External: true, BaselinePath: path, Baseline: baseline, Publisher: make(catalogBaseline), Conflicts: make(map[string][]string)}
	local := catalog.Stations()
	owned, used := make(map[string]radio.Station), make(map[string]bool)
	endpoints := make(map[string]radio.Station)
	for _, s := range local {
		used[s.ID] = true
		for _, alias := range s.Aliases {
			used[alias] = true
		}
		if address, err := remote.URL(s.StreamURL, nil); err == nil {
			endpoints[address.String()] = s
		}
		if s.ImportedFrom == location && strings.HasPrefix(s.FeedItemID, externalFeedPrefix) {
			owned[strings.TrimPrefix(s.FeedItemID, externalFeedPrefix)] = s
		}
	}
	seenIDs, seenEndpoints := make(map[string]bool), make(map[string]bool)
	_, catalogURLerr := remote.URL(location, nil)
	public := catalogURLerr == nil
	checked := make(map[string]error)
	checkEndpoint := func(raw string) error {
		address, err := remote.URL(raw, nil)
		if err != nil || !public {
			return err
		}
		host := address.Hostname()
		if prior, ok := checked[host]; ok {
			return prior
		}
		err = remote.CheckPublicHost(ctx, host)
		checked[host] = err
		return err
	}
	for _, s := range incoming.Stations {
		originID := s.ID
		if seenIDs[originID] {
			return nil, fmt.Errorf("catalog repeats station ID %q", originID)
		}
		seenIDs[originID] = true
		s.Aliases = nil
		if err := radio.ValidateStation(s); err != nil {
			return nil, err
		}
		address, err := remote.URL(s.StreamURL, nil)
		if err != nil {
			return nil, err
		}
		if err := checkEndpoint(s.StreamURL); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			plan.Rows = append(plan.Rows, fmt.Sprintf("Skip unavailable or restricted stream for %q", s.Name))
			continue
		}
		var allowed []string
		for _, backup := range s.BackupURLs {
			if err := checkEndpoint(backup); err == nil {
				allowed = append(allowed, backup)
			} else if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		s.BackupURLs = allowed
		old, exists := owned[originID]
		other, duplicate := endpoints[address.String()]
		if seenEndpoints[address.String()] || duplicate && (!exists || other.ID != old.ID) {
			plan.Rows = append(plan.Rows, fmt.Sprintf("Skip duplicate stream for %q", s.Name))
			continue
		}
		seenEndpoints[address.String()] = true
		s.ImportedFrom, s.FeedItemID = location, externalFeedPrefix+originID
		if exists {
			s.ID, s.Aliases = old.ID, old.Aliases
			plan.Publisher[s.FeedItemID] = s
			base, known := baseline[s.FeedItemID]
			merged, conflicts, err := mergeCatalogStation(old, base, s, known)
			if err != nil {
				return nil, err
			}
			s = merged
			if len(conflicts) > 0 {
				plan.Conflicts[s.ID] = conflicts
				plan.Rows = append(plan.Rows, fmt.Sprintf("%s · kept local %s", s.Name, strings.Join(conflicts, ", ")))
			}
			if reflect.DeepEqual(s, old) {
				continue
			}
			var changes bytes.Buffer
			fmt.Fprintf(&changes, "Changed %q [%s]\n", old.Name, old.ID)
			if err := showCatalogChanges(&changes, old, s); err != nil {
				return nil, err
			}
			plan.Rows = append(plan.Rows, strings.Split(strings.TrimSpace(changes.String()), "\n")...)
		} else {
			if used[s.ID] {
				s.ID = nextStationID(s.Name, used)
			}
			used[s.ID] = true
			plan.Publisher[s.FeedItemID] = s
			plan.Rows = append(plan.Rows, fmt.Sprintf("Add %q [%s]", s.Name, s.ID))
		}
		plan.Upserts = append(plan.Upserts, s)
	}
	for _, station := range local {
		if station.ImportedFrom == location && strings.HasPrefix(station.FeedItemID, externalFeedPrefix) && !seenIDs[strings.TrimPrefix(station.FeedItemID, externalFeedPrefix)] {
			plan.Missing = append(plan.Missing, station.ID)
			plan.Rows = append(plan.Rows, fmt.Sprintf("Missing %q [%s]", station.Name, station.ID))
		}
	}
	return plan, nil
}
