package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type remoteRecordingFinder interface {
	FindRecording(ctx context.Context, title, id string) ([]source.MediaItem, error)
}

func loadRemoteRecordingCopies(ctx context.Context, connections []metadata.RecordingConnection, out io.Writer) map[string][]source.MediaItem {
	jelly, closeJelly, jellyErr := jellyfin.Open(os.Getenv("DJ_MORSECODE_JELLYFIN_URL"), os.Getenv("DJ_MORSECODE_JELLYFIN_USERNAME"), providerCredential("jellyfin"))
	nav, closeNav, navErr := navidrome.Open(os.Getenv("DJ_MORSECODE_NAVIDROME_URL"), providerCredential("navidrome"))
	extra, closeExtra, extraErr := openExtraRemoteLibraries()
	defer closeExtra()
	if closeJelly != nil {
		defer closeJelly()
	}
	if closeNav != nil {
		defer closeNav()
	}
	if jellyErr != nil || navErr != nil || extraErr != nil {
		fmt.Fprintln(out, "Some remote libraries could not be configured.")
	}
	var finders []remoteRecordingFinder
	if jelly != nil {
		finders = append(finders, jelly)
	}
	if nav != nil {
		finders = append(finders, nav)
	}
	for _, client := range extra.Jellyfin {
		finders = append(finders, client)
	}
	for _, client := range extra.Navidrome {
		finders = append(finders, client)
	}
	if len(finders) == 0 {
		fmt.Fprintln(out, "No remote libraries are configured for lookup.")
		return nil
	}
	copies, limited, incomplete := resolveRemoteRecordingCopies(ctx, connections, finders)
	if limited {
		fmt.Fprintln(out, "Remote lookup covers the first 12 individual linked recordings.")
	}
	if incomplete {
		fmt.Fprintln(out, "Some remote copy lookups did not complete.")
	}
	return copies
}

func resolveRemoteRecordingCopies(ctx context.Context, connections []metadata.RecordingConnection, finders []remoteRecordingFinder) (map[string][]source.MediaItem, bool, bool) {
	type target struct{ title, id string }
	var targets []target
	seen := make(map[string]bool)
	for _, entry := range connections {
		id := relationshipRecordingID(entry)
		if id != "" && !seen[id] {
			targets = append(targets, target{entry.Name, id})
			seen[id] = true
		}
	}
	const limit = 12
	limited := len(targets) > limit
	targets = targets[:min(len(targets), limit)]
	type match struct {
		id    string
		items []source.MediaItem
		err   error
	}
	type providerResult []match
	channels := make([]chan providerResult, len(finders))
	for index, finder := range finders {
		done := make(chan providerResult, 1)
		channels[index] = done
		go func() {
			var result providerResult
			for _, target := range targets {
				items, err := finder.FindRecording(ctx, target.title, target.id)
				result = append(result, match{target.id, items, err})
				if ctx.Err() != nil {
					break
				}
			}
			done <- result
		}()
	}

	copies := make(map[string][]source.MediaItem)
	type copyID struct {
		library source.Source
		item    string
	}
	found := make(map[copyID]bool)
	incomplete := false
	for _, done := range channels {
		select {
		case result := <-done:
			for _, match := range result {
				incomplete = incomplete || match.err != nil
				for _, item := range match.items {
					key := copyID{item.Ref.Source, item.Ref.ID}
					if item.Valid() && item.Kind == source.MediaTrack && strings.EqualFold(item.RecordingID, match.id) && !found[key] {
						copies[match.id] = append(copies[match.id], item)
						found[key] = true
					}
				}
			}
		case <-ctx.Done():
			incomplete = true
		}
	}
	return copies, limited, incomplete
}
