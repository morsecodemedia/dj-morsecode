package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
)

func readOptionalJSON[T any](path string) (T, error) {
	var value T
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return value, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &value)
	}
	return value, err
}

func recapFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "dj-set-recaps.json"), err
}

func exportRecentCollections(state *portableState) error {
	stations, err := stationCollectionsDir()
	if err != nil {
		return err
	}
	state.StationCollections, err = readStationCollections(stations)
	if err != nil {
		return err
	}
	links, err := musicLinksDir()
	if err != nil {
		return err
	}
	state.MusicGroups, err = readOptionalJSON[[]musicLinkGroup](filepath.Join(links, "collections.json"))
	if err != nil {
		return err
	}
	for i, group := range state.MusicGroups {
		state.MusicGroups[i].URLs = cleanMusicGroupURLs(group.URLs)
	}
	recaps, err := recapFilePath()
	if err != nil {
		return err
	}
	state.SetRecaps, err = readOptionalJSON[[]setRecap](recaps)
	return err
}

func cleanMusicGroupURLs(raw []string) []string {
	var values []string
	for _, address := range raw {
		if link, err := parseMusicLink(address); err == nil && !slices.Contains(values, link.URL) {
			values = append(values, link.URL)
		}
	}
	return values
}

type recentCollectionReview struct {
	write func() error
}

func planCollectionMerge[T any](path string, local, incoming []T, key func(T) string, kind string, out io.Writer) recentCollectionReview {
	prior := slices.Clone(local)
	merged := slices.Clone(local)
	for _, entry := range incoming {
		if i := slices.IndexFunc(merged, func(value T) bool { return key(value) == key(entry) }); i >= 0 {
			if !reflect.DeepEqual(merged[i], entry) {
				fmt.Fprintf(out, "Keep local %s %q (name conflict).\n", kind, key(entry))
			}
			continue
		}
		fmt.Fprintf(out, "Add %s %q.\n", kind, key(entry))
		merged = append(merged, entry)
	}
	if len(local) == len(merged) {
		return recentCollectionReview{}
	}
	return recentCollectionReview{write: func() error {
		return saveReviewedPreference(path, func() ([]T, error) { return readOptionalJSON[[]T](path) }, prior, merged)
	}}
}

func reviewRecentCollections(state portableState, out io.Writer) ([]recentCollectionReview, error) {
	var plans []recentCollectionReview
	if len(state.SmartRules) > 0 {
		path, err := smartQueuePath()
		if err != nil {
			return nil, err
		}
		local, err := readOptionalJSON[[]smartQueueRule](path)
		if err != nil {
			return nil, err
		}
		for _, rule := range state.SmartRules {
			if !validQueueName(rule.Name) || !validRuleNumber(rule.MaxMinutes, 600) || !validRuleNumber(rule.UnheardDays, 3650) ||
				(rule.Folder != "" && !filepath.IsLocal(rule.Folder)) || len(rule.ExcludeArtists) > 1024 || len(rule.ExcludeGenres) > 1024 {
				return nil, fmt.Errorf("invalid smart queue in listening pack")
			}
		}
		plans = append(plans, planCollectionMerge(path, local, state.SmartRules, func(rule smartQueueRule) string { return strings.ToLower(rule.Name) }, "smart queue", out))
	}
	if len(state.StationCollections) > 0 {
		dir, err := stationCollectionsDir()
		if err != nil {
			return nil, err
		}
		existing, err := readStationCollections(dir)
		if err != nil {
			return nil, err
		}
		for _, collection := range state.StationCollections {
			if !validQueueName(collection.Name) || len(collection.IDs) == 0 || len(collection.IDs) > 4096 ||
				slices.ContainsFunc(collection.IDs, func(id string) bool { return !filepath.IsLocal(id) || filepath.Base(id) != id }) {
				continue
			}
			if i := slices.IndexFunc(existing, func(c stationCollection) bool { return c.key() == collection.key() }); i >= 0 {
				if !slices.Equal(existing[i].IDs, collection.IDs) {
					fmt.Fprintf(out, "Keep local station collection %q (name conflict).\n", collection.Name)
				}
				continue
			}
			existing = append(existing, collection)
			fmt.Fprintf(out, "Add station collection %q.\n", collection.Name)
			path := filepath.Join(dir, collection.key()+".json")
			plans = append(plans, recentCollectionReview{write: func() error { return writeStateJSON(path, collection, false) }})
		}
	}
	if len(state.MusicGroups) > 0 {
		dir, err := musicLinksDir()
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, "collections.json")
		local, err := readOptionalJSON[[]musicLinkGroup](path)
		if err != nil {
			return nil, err
		}
		var incoming []musicLinkGroup
		for _, group := range state.MusicGroups {
			if validQueueName(group.Name) {
				group.URLs = cleanMusicGroupURLs(group.URLs)
				incoming = append(incoming, group)
			}
		}
		plans = append(plans, planCollectionMerge(path, local, incoming, func(g musicLinkGroup) string { return strings.ToLower(g.Name) }, "Music Links collection", out))
	}
	if len(state.SetRecaps) > 0 {
		path, err := recapFilePath()
		if err != nil {
			return nil, err
		}
		local, err := readOptionalJSON[[]setRecap](path)
		if err != nil {
			return nil, err
		}
		var incoming []setRecap
		for _, recap := range state.SetRecaps {
			if validQueueName(recap.Name) && !recap.FinishedAt.IsZero() && len(recap.Visits) > 0 && len(recap.Visits) <= 40 {
				incoming = append(incoming, recap)
			}
		}
		plans = append(plans, planCollectionMerge(path, local, incoming, func(r setRecap) string { return r.Name + " · " + r.FinishedAt.UTC().Format(time.RFC3339Nano) }, "DJ Set recap", out))
	}
	return plans, nil
}
