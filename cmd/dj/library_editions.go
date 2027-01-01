package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const libraryEditionsUsage = "use library-editions local|jellyfin|navidrome|all QUERY [--library ID]"
const maxEditionCatalogTracks = 200000

func browseLibraryEditions(args []string, out io.Writer) error {
	if len(args) != 2 && len(args) != 4 {
		return errors.New(libraryEditionsUsage)
	}
	scope, query := args[0], args[1]
	id := ""
	if len(args) == 4 {
		id = args[3]
		if args[2] != "--library" || !remoteLibraryID.MatchString(id) || (scope != "jellyfin" && scope != "navidrome") {
			return errors.New(libraryEditionsUsage)
		}
	}
	if scope != "local" && scope != "all" && scope != "jellyfin" && scope != "navidrome" {
		return errors.New(libraryEditionsUsage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var allItems []source.MediaItem
	if scope == "local" || scope == "all" {
		roots, err := configuredLocalLibraries()
		if err != nil {
			return err
		}
		m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
		items, err := m.discoverLocalItems(ctx)
		if err != nil {
			return err
		}
		indexLocalTracks(ctx, items, loadLocalIndex(localIndexPath()))
		if err := ctx.Err(); err != nil {
			return err
		}
		allItems = slices.DeleteFunc(items, func(item source.MediaItem) bool { return !hasEditionMetadata(item) })
		if len(allItems) > maxEditionCatalogTracks {
			return errors.New("local edition catalog exceeds 200,000 tracks with album information")
		}
	}
	var clients []remoteCatalogPager
	if scope == "all" {
		for _, provider := range []string{"jellyfin", "navidrome"} {
			client, close, err := openRemoteCatalog(provider, "")
			if errors.Is(err, errRemoteCatalogUnavailable) {
				continue
			}
			if err != nil {
				return err
			}
			defer close()
			clients = append(clients, client)
		}
		libraries, close, err := openExtraRemoteLibraries()
		defer close()
		if err != nil {
			return err
		}
		clients = append(clients, catalogPagers(libraries, "all")...)
	} else if scope != "local" {
		client, close, err := openRemoteCatalog(scope, id)
		if err != nil {
			return err
		}
		defer close()
		clients = append(clients, client)
	}
	for _, client := range clients {
		items, err := readCatalogEditionTracks(ctx, client)
		if err != nil {
			src := client.CatalogSource()
			return fmt.Errorf("%s library %q: %w", src.Kind, src.ID, err)
		}
		if len(allItems)+len(items) > maxEditionCatalogTracks {
			return errors.New("combined edition catalog exceeds 200,000 tracks with album information; select a single library")
		}
		allItems = append(allItems, items...)
	}
	return renderLibraryEditions(allItems, query, out)
}

func hasEditionMetadata(item source.MediaItem) bool {
	return item.Kind == source.MediaTrack && item.Album != ""
}

func readCatalogEditionTracks(ctx context.Context, client remoteCatalogPager) ([]source.MediaItem, error) {
	const pageSize = 100
	var revision string
	revisionSource, supportsRevision := client.(catalogRevisioner)
	if supportsRevision {
		revision = revisionSource.CatalogRevision(ctx)
	}
	var items []source.MediaItem
	seen := make(map[string]struct{})
	for offset := 0; ; offset += pageSize {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, size, err := client.CatalogTrackPage(ctx, offset, pageSize)
		if err != nil {
			return nil, errors.New("could not read the configured library page")
		}
		if size != len(page) || size > pageSize || offset+size > maxEditionCatalogTracks {
			return nil, fmt.Errorf("invalid remote library page or more than %d tracks", maxEditionCatalogTracks)
		}
		for _, item := range page {
			if item.Ref.ID == "" || item.Ref.Source != client.CatalogSource() {
				return nil, errors.New("remote catalog returned an invalid track reference")
			}
			if _, duplicate := seen[item.Ref.ID]; duplicate {
				return nil, errors.New("remote catalog changed during browsing; retry")
			}
			seen[item.Ref.ID] = struct{}{}
			if hasEditionMetadata(item) {
				items = append(items, item)
			}
		}
		if size < pageSize {
			break
		}
	}
	if revision != "" && revisionSource.CatalogRevision(ctx) != revision {
		return nil, errors.New("remote catalog changed during browsing; retry after the scan finishes")
	}
	return items, nil
}

type libraryEditionKey struct {
	source       source.Source
	id           string
	unidentified bool
}

type libraryEdition struct {
	artist, album string
	tracks        []source.MediaItem
	matches       bool
}

func renderLibraryEditions(items []source.MediaItem, query string, out io.Writer) error {
	groups := make(map[libraryEditionKey]libraryEdition)
	for _, item := range items {
		if !hasEditionMetadata(item) {
			continue
		}
		key := libraryEditionKey{source: item.Ref.Source, id: item.AlbumID}
		switch {
		case item.Ref.Source.Kind == source.KindLocal:
			key.id = path.Dir(item.Ref.ID) + "\x00" + item.Album
		case key.id == "" || key.id == "00000000000000000000000000000000" || key.id == "00000000-0000-0000-0000-000000000000":
			key.id, key.unidentified = item.Ref.ID, true
		}
		group := groups[key]
		if len(group.tracks) == 0 {
			group.artist, group.album = item.Artist, item.Album
		}
		if item.AlbumArtist != "" {
			group.artist = item.AlbumArtist
		}
		group.matches = group.matches || matchesDiscovery(query, item.Artist, item.AlbumArtist, item.Album)
		group.tracks = append(group.tracks, item)
		groups[key] = group
	}
	maps.DeleteFunc(groups, func(_ libraryEditionKey, group libraryEdition) bool { return !group.matches })
	keys := slices.SortedFunc(maps.Keys(groups), func(a, b libraryEditionKey) int {
		first, second := groups[a], groups[b]
		return cmp.Or(cmp.Compare(first.artist, second.artist), cmp.Compare(first.album, second.album),
			cmp.Compare(a.source.Kind, b.source.Kind), cmp.Compare(a.source.ID, b.source.ID),
			cmp.Compare(a.source.URI, b.source.URI), cmp.Compare(a.id, b.id))
	})
	if len(keys) == 0 {
		_, err := fmt.Fprintln(out, "No matching releases.")
		return err
	}
	for _, key := range keys[:min(len(keys), 100)] {
		group := groups[key]
		label := fmt.Sprintf("edition %q", key.id)
		switch {
		case key.unidentified:
			label = fmt.Sprintf("edition unknown · track %q", key.id)
		case key.source.Kind == source.KindLocal:
			dir, _, _ := strings.Cut(key.id, "\x00")
			label = fmt.Sprintf("folder %q", dir)
		}
		if _, err := fmt.Fprintf(out, "%q · %q · %s library %q · %s\n", group.artist, group.album, key.source.Kind, key.source.ID, label); err != nil {
			return err
		}
		slices.SortStableFunc(group.tracks, func(a, b source.MediaItem) int {
			return cmp.Or(cmp.Compare(a.DiscNumber, b.DiscNumber), cmp.Compare(a.TrackNumber, b.TrackNumber), cmp.Compare(a.Title, b.Title))
		})
		for _, item := range group.tracks {
			if _, err := fmt.Fprintf(out, "  %d.%02d · %q · %s\n", item.DiscNumber, item.TrackNumber, item.Title, item.Ref.Source.Kind); err != nil {
				return err
			}
		}
	}
	if len(keys) > 100 {
		_, err := fmt.Fprintf(out, "Showing 100 of %d edition groups.\n", len(keys))
		return err
	}
	return nil
}
