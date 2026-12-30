package main

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func reportStateConsistency(out io.Writer, strict bool) error {
	issues := 0
	root, err := appConfigPath(".")
	if err != nil {
		return err
	}
	files, err := collectRecovery(root)
	if err != nil {
		return err
	}
	if err := reopenRecoveryFiles(root, files, out); err != nil {
		return err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	keys := make(map[string]bool)
	for _, station := range catalog.Stations() {
		for _, url := range station.Endpoints(radio.StreamPreference{}) {
			keys[radioEndpointKey(station.ID, url)] = true
		}
	}
	offsets, err := readOptionalJSON[map[string]int64](filepath.Join(root, radioEndpointOffsetsFile))
	if err != nil {
		return err
	}
	unmapped := 0
	for key := range offsets {
		if !keys[key] {
			unmapped++
		}
	}
	issues += unmapped
	fmt.Fprintf(out, "%d endpoint corrections have no current direct station endpoint · review radio-lyric-calibrate list\n", unmapped)
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	_, feeds, _ := openEpisodeCache()
	m := model{MusicRoots: roots, MusicDirectory: configuredMusicDirectory(), EpisodeCache: feeds, ObservationHistory: observation.OpenUserListeningSink()}
	_, state, err := openQueueState()
	if err != nil {
		return err
	}
	for i, item := range state.Upcoming {
		if item.Ref.Source.Kind == source.KindLocal {
			if _, err := m.localPlaybackPath(item); err != nil {
				issues++
				fmt.Fprintf(out, "Queue item %d has no available local source · use library reindex or queue preflight\n", i+1)
			}
		}
	}
	dir, err := mediaBookmarksRoot()
	if err != nil {
		return err
	}
	moments, err := readSavedMoments(dir, m.legacyMomentItems())
	if err != nil {
		return err
	}
	momentIDs := make(map[string]bool)
	for _, mark := range moments {
		momentIDs[savedMomentCollectionID(mark)] = true
	}
	collectionsDir, err := savedMomentCollectionsDir()
	if err != nil {
		return err
	}
	collections, err := readSavedMomentCollections(collectionsDir)
	if err != nil {
		return err
	}
	for _, collection := range collections {
		if slices.ContainsFunc(collection.Moments, func(id string) bool { return !momentIDs[id] }) {
			issues++
			fmt.Fprintf(out, "Moment collection %q contains an unavailable reference · use moment-collection show\n", collection.Name)
		}
	}
	_, err = fmt.Fprintf(out, "Checked %d saved state files, %d queue entries and %d moment collections.\n", len(files), len(state.Upcoming), len(collections))
	if err == nil && strict && issues > 0 {
		return fmt.Errorf("%d unresolved references found", issues)
	}

	return err
}
