package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type remoteCatalogPager interface {
	CatalogSource() source.Source
	CatalogTrackPage(context.Context, int, int) ([]source.MediaItem, int, error)
}

func refreshRemoteLibraryCommand(args []string, out io.Writer) error {
	var apply, skipUnchanged bool
	var positional []string
	for _, arg := range args {
		switch arg {
		case "--apply":
			apply = true
		case "--skip-unchanged":
			skipUnchanged = true
		default:
			positional = append(positional, arg)
		}
	}
	args = positional
	if len(args) < 1 || len(args) > 2 || len(args) == 2 && strings.HasPrefix(args[1], "--") {
		return fmt.Errorf("use dj remote-library-refresh jellyfin|navidrome [LIBRARY_ID] [--apply] [--skip-unchanged]")
	}
	var client remoteCatalogPager
	if len(args) == 2 {
		libraries, close, err := openExtraRemoteLibraries()
		defer close()
		switch args[0] {
		case "jellyfin":
			i := slices.IndexFunc(libraries.Jellyfin, func(c *jellyfin.Client) bool { return strings.EqualFold(c.CatalogSource().ID, args[1]) })
			if i >= 0 {
				client = libraries.Jellyfin[i]
			}
		case "navidrome":
			i := slices.IndexFunc(libraries.Navidrome, func(c *navidrome.Client) bool { return strings.EqualFold(c.CatalogSource().ID, args[1]) })
			if i >= 0 {
				client = libraries.Navidrome[i]
			}
		}
		if client == nil && err != nil {
			return err
		}
	} else {
		switch args[0] {
		case "jellyfin":
			c, close, err := jellyfin.Open(os.Getenv("DJ_MORSECODE_JELLYFIN_URL"), os.Getenv("DJ_MORSECODE_JELLYFIN_USERNAME"), providerCredential("jellyfin"))
			if err != nil {
				return err
			}
			if c != nil {
				defer close()
				client = c
			}
		case "navidrome":
			c, close, err := navidrome.Open(os.Getenv("DJ_MORSECODE_NAVIDROME_URL"), providerCredential("navidrome"))
			if err != nil {
				return err
			}
			if c != nil {
				defer close()
				client = c
			}
		}
	}
	if client == nil {
		return fmt.Errorf("the selected remote music library is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	report, reused, err := refreshRemoteCatalog(ctx, client, apply, skipUnchanged)
	if err != nil {
		return err
	}
	if reused {
		_, err = fmt.Fprintf(out, "Navidrome reports the same completed scan · %d tracks in the saved baseline.\n", report.Unchanged)
		return err
	}
	_, err = fmt.Fprintf(out, "%d added · %d changed · %d removed · %d unchanged\n", report.Added, report.Changed, report.Removed, report.Unchanged)
	return err
}

type remoteCatalogBaseline struct {
	Tracks   map[string][32]byte `json:"tracks"`
	Revision string              `json:"revision,omitempty"`
}

func (b *remoteCatalogBaseline) UnmarshalJSON(data []byte) error {
	type current remoteCatalogBaseline
	var parsed current
	if err := json.Unmarshal(data, &parsed); err == nil && parsed.Tracks != nil {
		*b = remoteCatalogBaseline(parsed)
		return nil
	}
	return json.Unmarshal(data, &b.Tracks)
}

type catalogRevisioner interface {
	CatalogRevision(context.Context) string
}

func refreshRemoteCatalog(ctx context.Context, client remoteCatalogPager, apply, skipUnchanged bool) (ReindexReport, bool, error) {
	const pageSize, maxTracks = 100, 50000
	var report ReindexReport
	identity, err := json.Marshal(client.CatalogSource())
	if err != nil {
		return report, false, err
	}
	path, err := appConfigPath(fmt.Sprintf("remote-index-%x.json", sha256.Sum256(identity)))
	if err != nil {
		return report, false, err
	}
	previous, err := readOptionalJSON[remoteCatalogBaseline](path)
	if err != nil {
		return report, false, err
	}
	var revision string
	revisionClient, _ := client.(catalogRevisioner)
	if revisionClient != nil && (skipUnchanged || apply) {
		revision = revisionClient.CatalogRevision(ctx)
		if skipUnchanged && revision != "" && revision == previous.Revision {
			report.Unchanged = len(previous.Tracks)
			return report, true, nil
		}
	}
	next := make(map[string][32]byte, len(previous.Tracks))
	for offset := 0; ; {
		items, size, err := client.CatalogTrackPage(ctx, offset, pageSize)
		if err != nil {
			return report, false, err
		}
		if size != len(items) || size > pageSize || offset+size > maxTracks {
			return report, false, fmt.Errorf("remote catalog returned an invalid page or exceeded %d tracks", maxTracks)
		}
		for _, item := range items {
			if item.Ref.ID == "" {
				return report, false, fmt.Errorf("remote catalog returned a track without an ID")
			}
			key := fmt.Sprintf("%x", sha256.Sum256([]byte(item.Ref.ID)))
			if _, seen := next[key]; seen {
				return report, false, fmt.Errorf("remote catalog changed during the scan; retry the refresh")
			}
			metadata, err := json.Marshal(item)
			if err != nil {
				return report, false, err
			}
			next[key] = sha256.Sum256(metadata)
		}
		offset += size
		if size < pageSize {
			break
		}
	}
	for key, value := range next {
		old, ok := previous.Tracks[key]
		switch {
		case !ok:
			report.Added++
		case old != value:
			report.Changed++
		default:
			report.Unchanged++
		}
	}
	for key := range previous.Tracks {
		if _, ok := next[key]; !ok {
			report.Removed++
		}
	}
	if revision != "" && revisionClient.CatalogRevision(ctx) != revision {
		return report, false, fmt.Errorf("Navidrome scan changed during refresh; retry when scanning finishes")
	}
	if apply {
		baseline := remoteCatalogBaseline{Tracks: next, Revision: revision}
		err = saveReviewedPreference(path, func() (remoteCatalogBaseline, error) { return readOptionalJSON[remoteCatalogBaseline](path) }, previous, baseline)
	}
	return report, false, err
}
