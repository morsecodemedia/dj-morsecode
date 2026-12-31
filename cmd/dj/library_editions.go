package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func browseLibraryEditions(args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf("use library-editions local|jellyfin|navidrome QUERY")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var items []source.MediaItem
	var client remoteCatalogPager
	switch args[0] {
	case "local":
		roots, err := configuredLocalLibraries()
		if err != nil {
			return err
		}
		m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
		items, err = m.discoverLocalItems(ctx)
		if err != nil {
			return err
		}
		indexLocalTracks(ctx, items, loadLocalIndex(localIndexPath()))
	case "jellyfin":
		c, close, err := jellyfin.Open(os.Getenv("DJ_MORSECODE_JELLYFIN_URL"), os.Getenv("DJ_MORSECODE_JELLYFIN_USERNAME"), providerCredential("jellyfin"))
		if err != nil {
			return err
		}
		if c == nil {
			return fmt.Errorf("configure Jellyfin first")
		}
		defer close()
		client = c
	case "navidrome":
		c, close, err := navidrome.Open(os.Getenv("DJ_MORSECODE_NAVIDROME_URL"), providerCredential("navidrome"))
		if err != nil {
			return err
		}
		if c == nil {
			return fmt.Errorf("configure Navidrome first")
		}
		defer close()
		client = c
	default:
		return fmt.Errorf("choose local, jellyfin, or navidrome")
	}
	if client != nil {
		for offset := 0; offset < 1000; offset += 100 {
			page, sz, err := client.CatalogTrackPage(ctx, offset, 100)
			if err != nil {
				return fmt.Errorf("could not read the configured library page")
			}
			if sz != len(page) || sz > 100 {
				return fmt.Errorf("invalid remote library page")
			}
			items = append(items, page...)
			if sz < 100 {
				break
			}
		}
		if len(items) == 1000 {
			fmt.Fprintln(out, "Remote preview covers the first 1000 tracks.")
		}
	}
	return renderLibraryEditions(items, args[1], out)
}

func renderLibraryEditions(items []source.MediaItem, query string, out io.Writer) error {
	type edition struct{ Artist, Album, ID string }
	groups := make(map[edition][]source.MediaItem)
	for _, item := range items {
		if item.Kind != source.MediaTrack || item.Album == "" || !matchesDiscovery(query, item.Artist, item.AlbumArtist, item.Album) {
			continue
		}
		artist := item.AlbumArtist
		if artist == "" {
			artist = item.Artist
		}
		id := item.Ref.Source.ID
		if item.Ref.Source.Kind == source.KindLocal {
			id += "/" + path.Dir(item.Ref.ID)
		}
		key := edition{artist, item.Album, id}
		groups[key] = append(groups[key], item)
	}
	keys := make([]edition, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b edition) int {
		return cmp.Or(strings.Compare(a.Artist, b.Artist), strings.Compare(a.Album, b.Album), strings.Compare(a.ID, b.ID))
	})
	for _, key := range keys[:min(len(keys), 100)] {
		if _, err := fmt.Fprintf(out, "%q · %q · edition %q\n", key.Artist, key.Album, key.ID); err != nil {
			return err
		}
		tracks := groups[key]
		slices.SortStableFunc(tracks, func(a, b source.MediaItem) int {
			return cmp.Or(cmp.Compare(a.DiscNumber, b.DiscNumber), cmp.Compare(a.TrackNumber, b.TrackNumber), strings.Compare(a.Title, b.Title))
		})
		for _, item := range tracks {
			fmt.Fprintf(out, "  %d.%02d · %q · %s\n", item.DiscNumber, item.TrackNumber, item.Title, item.Ref.Source.Kind)
		}
	}
	if len(keys) == 0 {
		_, err := fmt.Fprintln(out, "No matching releases.")
		return err
	}
	return nil
}
