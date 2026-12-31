package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const localIndexVersion = 2

type cachedLocalTrack struct {
	Version  int
	Item     source.MediaItem
	Size     int64
	Modified int64
}

func localIndexPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "dj-morsecode", "local-index.json")
}

func loadLocalIndex(path string) map[string]cachedLocalTrack {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var tracks map[string]cachedLocalTrack
	if json.Unmarshal(data, &tracks) != nil {
		return nil
	}
	return tracks
}

func indexLocalTracks(ctx context.Context, items []source.MediaItem, cached map[string]cachedLocalTrack) {
	next := make(map[string]cachedLocalTrack, len(items))
	for i, item := range items {
		if ctx.Err() != nil {
			return
		}
		info, err := os.Stat(item.Ref.URI)
		if err != nil {
			continue
		}
		modified := info.ModTime().UnixNano()
		entry, ok := cached[item.Ref.URI]
		if ok && entry.Item.Ref.Source == item.Ref.Source && entry.Item.Kind == item.Kind && entry.Size == info.Size() && entry.Modified == modified && entry.Version == localIndexVersion {
			items[i] = entry.Item
		} else {
			library.ReadTags(ctx, &items[i])
		}
		next[item.Ref.URI] = cachedLocalTrack{Version: localIndexVersion, Item: items[i], Size: info.Size(), Modified: modified}
	}
	if path := localIndexPath(); path != "" && ctx.Err() == nil {
		_ = withStateLock(path, func() error { return saveStateJSON(path, next) })
	}
}

func cachedLocalItems(directory string, entries map[string]cachedLocalTrack) []source.MediaItem {
	if directory == "" {
		return nil
	}
	root, err := filepath.Abs(directory)
	if err != nil {
		return nil
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}
	var items []source.MediaItem
	for _, entry := range entries {
		if entry.Item.Ref.Source.URI == root {
			items = append(items, entry.Item)
		}
	}
	return items
}
