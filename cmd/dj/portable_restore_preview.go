package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func readRestoreMapping(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 32<<10)
	if err != nil {
		return nil, err
	}
	var mapping map[string]string
	if err := json.Unmarshal(data, &mapping); err != nil || mapping == nil || len(mapping) > 33 {
		return nil, fmt.Errorf("use a JSON object mapping exported library IDs to configured library IDs")
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return nil, err
	}
	for from, to := range mapping {
		if from != "" && (!filepath.IsLocal(from) || filepath.Base(from) != from) {
			return nil, fmt.Errorf("invalid source library ID in mapping")
		}
		dir := roots[to]
		if to == "" {
			dir = configuredMusicDirectory()
		}
		if dir == "" {
			return nil, fmt.Errorf("a mapping target is not a configured library")
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("a mapped library root is unavailable")
		}
	}
	return mapping, nil
}

func restoreLocalRoot() string {
	dir := configuredMusicDirectory()
	if dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			root, _ := filepath.EvalSymlinks(abs)
			return root
		}
	}
	return ""
}

type restoreResolution struct {
	Label, Group string
	Available    bool
	Path         string
}

func planRestoreResolution(state portableState, mapping map[string]string) ([]restoreResolution, error) {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return nil, err
	}
	stationIDs := make(map[string]bool)
	for _, station := range catalog.Stations() {
		stationIDs[station.ID] = true
		for _, alias := range station.Aliases {
			stationIDs[alias] = true
		}
	}
	ids := slices.Concat(state.Favorites, state.HiddenStations, state.ReducedStations)
	for _, collection := range state.StationCollections {
		ids = append(ids, collection.IDs...)
	}
	for _, recap := range state.SetRecaps {
		for _, visit := range recap.Visits {
			ids = append(ids, visit.StationID)
		}
	}
	slices.Sort(ids)
	var result []restoreResolution
	for _, id := range slices.Compact(ids) {
		result = append(result, restoreResolution{Label: cleanStationName(id), Group: "Stations", Available: stationIDs[id]})
	}
	var media []source.MediaItem
	media = append(media, state.Upcoming...)
	for _, item := range state.Positions {
		media = append(media, item.Item)
	}
	for _, item := range state.Saved {
		media = append(media, item.Media)
		media = append(media, item.Alternates...)
	}
	for _, item := range state.NamedQueues {
		media = append(media, item.Items...)
	}
	for _, item := range state.Moments {
		media = append(media, item.Item)
	}
	nav, closeNav, _ := navidrome.Open(os.Getenv("DJ_MORSECODE_NAVIDROME_URL"), providerCredential("navidrome"))
	if closeNav != nil {
		defer closeNav()
	}
	jelly, closeJelly, _ := jellyfin.Open(os.Getenv("DJ_MORSECODE_JELLYFIN_URL"), os.Getenv("DJ_MORSECODE_JELLYFIN_USERNAME"), providerCredential("jellyfin"))
	if closeJelly != nil {
		defer closeJelly()
	}
	extra, closeExtra, _ := openExtraRemoteLibraries()
	defer closeExtra()
	libraries := model{Navidrome: nav, Jellyfin: jelly, ExtraRemoteLibraries: extra}
	root := restoreLocalRoot()
	for _, original := range media {
		if !original.Valid() {
			continue
		}
		item := restoreMappedPortableItem(original, root, mapping)
		label := cleanStationName(strings.TrimSpace(original.Title))
		if label == "" {
			label = "unnamed item"
		}
		row := restoreResolution{Label: label, Available: item.Valid()}
		switch original.Ref.Source.Kind {
		case source.KindLocal:
			row.Group, row.Path = "Local files", item.Ref.URI
		case source.KindNavidrome:
			row.Group = "Navidrome"
			_, err := libraries.navidromeFor(item).PlaybackURL(item)
			row.Available = err == nil
		case source.KindJellyfin:
			row.Group = "Jellyfin"
			_, err := libraries.jellyfinFor(item).StreamTarget(item)
			row.Available = err == nil
		case source.KindPodcast:
			row.Group = "Podcast references"
			_, err := remote.URL(item.Ref.URI, nil)
			row.Available = err == nil
		case source.KindYouTube:
			row.Group = "YouTube references"
		default:
			continue
		}
		result = append(result, row)
	}
	return result, nil
}

func printRestoreResolution(out io.Writer, plan []restoreResolution) {
	counts := make(map[string][2]int)
	details := 0
	for _, row := range plan {
		count := counts[row.Group]
		count[1]++
		if row.Available {
			count[0]++
		} else if details < 12 {
			fmt.Fprintf(out, "Unavailable · %s · %s\n", row.Group, row.Label)
			details++
		}
		counts[row.Group] = count
	}
	for _, group := range []string{"Stations", "Local files", "Navidrome", "Jellyfin", "Podcast references", "YouTube references"} {
		if count, ok := counts[group]; ok {
			fmt.Fprintf(out, "%s · %d/%d resolve locally or match configuration.\n", group, count[0], count[1])
		}
	}
	if len(plan) > 0 {
		fmt.Fprintln(out, "The preview checks local files and provider configuration. Remote playback is untested. Unavailable local files are skipped. Station markers and valid provider references can be restored for later use.")
	}
}
