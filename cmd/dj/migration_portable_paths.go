package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var reversiblePortableFiles = []string{
	migrationQueueFile, "media-progress.json", "listening-profiles.json", "followed-radio-shows.json",
	"smart-queues.json", "dj-set-recaps.json",
}

var reversibleMarkerDirectories = []string{"favorites", "pinned-intents", "hidden-stations", "reduced-stations"}
var reversibleCollectionDirectories = []string{"named-queues", "music-links", "saved-dj-sets", "personal-dj-notes", "station-collections"}

const maxReversibleMigrationFiles = 1000

func reversiblePortablePath(name string) bool {
	if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name {
		return false
	}
	if slices.Contains(reversiblePortableFiles, name) {
		return true
	}
	dir, base := filepath.ToSlash(filepath.Dir(name)), filepath.Base(name)
	switch {
	case slices.Contains(reversibleMarkerDirectories, dir):
		return true
	case strings.HasPrefix(base, ".") || filepath.Ext(base) != ".json":
		return false
	case slices.Contains(reversibleCollectionDirectories, dir):
		return true
	default:
		return filepath.Dir(dir) == "media-bookmarks" && editionStateID.MatchString(filepath.Base(dir)+".json")
	}
}

func reversiblePortableDirectories(state portableState) []string {
	var dirs []string
	for _, section := range []struct {
		dir   string
		count int
	}{
		{"favorites", len(state.Favorites)}, {"pinned-intents", len(state.Pinned)},
		{"hidden-stations", len(state.HiddenStations)}, {"reduced-stations", len(state.ReducedStations)},
		{"named-queues", len(state.NamedQueues)}, {"music-links", len(state.MusicLinks) + len(state.MusicGroups)},
		{"saved-dj-sets", len(state.DJSets)}, {"personal-dj-notes", len(state.PersonalNotes)},
		{"station-collections", len(state.StationCollections)}, {"media-bookmarks", len(state.Moments)},
	} {
		if section.count > 0 {
			dirs = append(dirs, section.dir)
		}
	}
	return dirs
}

func collectReversiblePortablePaths(root string, dirs []string) ([]string, error) {
	var names []string
	for _, dir := range dirs {
		entries, err := readReversibleDirectory(filepath.Join(root, dir))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if dir == "media-bookmarks" && editionStateID.MatchString(entry.Name()+".json") {
				sub := filepath.Join(dir, entry.Name())
				moments, err := readReversibleDirectory(filepath.Join(root, sub))
				if err != nil {
					return nil, err
				}
				for _, moment := range moments {
					name := filepath.ToSlash(filepath.Join(sub, moment.Name()))
					if reversiblePortablePath(name) && !moment.IsDir() {
						names = append(names, name)
					}
				}
			} else if name := dir + "/" + entry.Name(); !entry.IsDir() && reversiblePortablePath(name) {
				names = append(names, name)
			}
			if len(names) > maxReversibleMigrationFiles {
				return nil, fmt.Errorf("portable migration covers more than %d files", maxReversibleMigrationFiles)
			}
		}
	}
	return names, nil
}

func readReversibleDirectory(path string) ([]os.DirEntry, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("invalid migration directory %q", filepath.Base(path))
	}
	return os.ReadDir(path)
}
