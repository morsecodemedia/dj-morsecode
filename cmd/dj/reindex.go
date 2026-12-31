package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
)

// ReindexReport describes changes found while refreshing one configured library root.
type ReindexReport struct {
	Root      string `json:"root"`
	Added     int    `json:"added"`
	Changed   int    `json:"changed"`
	Removed   int    `json:"removed"`
	Unchanged int    `json:"unchanged"`
}

// ReindexLibraryRoot scans and refreshes a single configured library root without playback.
// apply=false is read-only; apply=true updates only entries belonging to this root.
func ReindexLibraryRoot(ctx context.Context, root string, apply bool) (ReindexReport, error) {
	var report ReindexReport
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return report, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return report, err
	}
	report.Root = root
	roots, err := configuredLocalLibraries()
	if err != nil {
		return report, err
	}
	var id string
	for _, candidate := range slices.Sorted(maps.Keys(roots)) {
		path := roots[candidate]
		resolved, e := filepath.EvalSymlinks(path)
		if e == nil {
			resolved, e = filepath.Abs(resolved)
		}
		if e == nil && resolved == root {
			id = candidate
			break
		}
	}
	legacy := configuredMusicDirectory()
	if id == "" && (legacy == "" || root != mustResolvedRoot(legacy)) {
		return report, fmt.Errorf("root is not configured")
	}
	items, err := (library.MediaCatalog{ID: id, Directory: root}).Items(ctx)
	if err != nil {
		return report, err
	}
	path := localIndexPath()
	if path == "" {
		return report, fmt.Errorf("local index path unavailable")
	}
	cached := loadLocalIndex(path)
	next := make(map[string]cachedLocalTrack, len(items))
	seen := map[string]bool{}
	for i := range items {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		item := items[i]
		info, e := os.Stat(item.Ref.URI)
		if e != nil {
			return report, e
		}
		seen[item.Ref.URI] = true
		prior, ok := cached[item.Ref.URI]
		if !ok {
			report.Added++
		} else if prior.Item.Ref.Source != item.Ref.Source || prior.Item.Kind != item.Kind || prior.Version != localIndexVersion || prior.Size != info.Size() || prior.Modified != info.ModTime().UnixNano() {
			report.Changed++
		} else {
			report.Unchanged++
		}
		if ok && prior.Item.Ref.Source == item.Ref.Source && prior.Item.Kind == item.Kind && prior.Version == localIndexVersion && prior.Size == info.Size() && prior.Modified == info.ModTime().UnixNano() {
			item = prior.Item
		} else {
			library.ReadTags(ctx, &item)
		}
		next[item.Ref.URI] = cachedLocalTrack{Version: localIndexVersion, Item: item, Size: info.Size(), Modified: info.ModTime().UnixNano()}
	}
	for p, prior := range cached {
		if prior.Item.Ref.Source.URI == root && !seen[p] {
			report.Removed++
		} else if prior.Item.Ref.Source.URI != root {
			next[p] = prior
		}
	}
	if apply {
		err := withStateLock(path, func() error {
			if !reflect.DeepEqual(loadLocalIndex(path), cached) {
				return errStateChanged
			}
			return saveStateJSON(path, next)
		})
		if err != nil {
			return report, err
		}
	}
	return report, nil
}

func mustResolvedRoot(path string) string {
	value, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	value, err = filepath.Abs(value)
	if err != nil {
		return ""
	}
	return value
}
