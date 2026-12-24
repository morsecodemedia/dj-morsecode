package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func configuredLocalLibraries() (map[string]string, error) {
	spec := strings.TrimSpace(os.Getenv("DJ_MORSECODE_MUSIC_ROOTS"))
	if spec == "" {
		return nil, nil
	}
	var roots map[string]string
	if err := json.Unmarshal([]byte(spec), &roots); err != nil {
		return nil, errors.New("DJ_MORSECODE_MUSIC_ROOTS must be a JSON object of library IDs and paths")
	}
	if len(roots) > 32 {
		return nil, errors.New("configure at most 32 music folders")
	}
	for id, path := range roots {
		if !filepath.IsLocal(id) || filepath.Base(id) != id || strings.TrimSpace(path) == "" {
			return nil, errors.New("each music folder needs a stable ID and a path")
		}
	}
	return roots, nil
}

func (m model) hasLocalMusic() bool {
	return m.MusicDirectory != "" || len(m.MusicRoots) > 0
}

func (m model) localCatalogs() []library.MediaCatalog {
	keys := make([]string, 0, len(m.MusicRoots))
	for id := range m.MusicRoots {
		keys = append(keys, id)
	}
	slices.Sort(keys)
	var catalogs []library.MediaCatalog
	if m.MusicDirectory != "" {
		catalogs = append(catalogs, library.MediaCatalog{Directory: m.MusicDirectory})
	}
	for _, id := range keys {
		catalogs = append(catalogs, library.MediaCatalog{ID: id, Directory: m.MusicRoots[id]})
	}
	return catalogs
}

func (m model) discoverLocalItems(ctx context.Context) ([]source.MediaItem, error) {
	var items []source.MediaItem
	var failures []error
	for _, catalog := range m.localCatalogs() {
		media, err := catalog.Items(ctx)
		items = append(items, media...)
		if err != nil {
			failures = append(failures, err)
		}
	}
	return items, errors.Join(failures...)
}

func (m model) cachedMusic(entries map[string]cachedLocalTrack) []source.MediaItem {
	var items []source.MediaItem
	for _, catalog := range m.localCatalogs() {
		for _, item := range cachedLocalItems(catalog.Directory, entries) {
			if item.Ref.Source.ID == catalog.ID {
				items = append(items, item)
			}
		}
	}
	return items
}

func (m model) localPlaybackPath(item source.MediaItem) (string, error) {
	address, err := m.configuredLocalPlaybackPath(item)
	if err == nil {
		return address, nil
	}
	path, pathErr := localRelinkPath()
	if pathErr == nil {
		entries, _ := readOptionalJSON[map[string]source.MediaItem](path)
		if replacement, ok := entries[progressKey(item)]; ok && replacement.Kind == item.Kind {
			if address, relErr := m.configuredLocalPlaybackPath(replacement); relErr == nil {
				return address, nil
			}
		}
	}
	return "", err
}

func (m model) configuredLocalPlaybackPath(item source.MediaItem) (string, error) {
	id := item.Ref.Source.ID
	if id != "" {
		path, ok := m.MusicRoots[id]
		if !ok {
			return "", fmt.Errorf("local music library %q is not configured", id)
		}
		return (library.MediaCatalog{ID: id, Directory: path}).PlaybackPath(item)
	}
	if m.MusicDirectory != "" {
		if path, err := (library.MediaCatalog{Directory: m.MusicDirectory}).PlaybackPath(item); err == nil {
			return path, nil
		}
	}
	for _, dir := range m.MusicRoots {
		if path, err := (library.MediaCatalog{Directory: dir}).PlaybackPath(item); err == nil {
			return path, nil
		}
	}
	return (library.MediaCatalog{Directory: m.MusicDirectory}).PlaybackPath(item)
}
