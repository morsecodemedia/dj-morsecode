package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"golang.org/x/sys/unix"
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
	id := ""
	if len(args) == 2 {
		id = args[1]
	}
	client, close, err := openRemoteCatalog(args[0], id)
	if err != nil {
		return err
	}
	defer close()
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

func openRemoteCatalog(provider, id string) (remoteCatalogPager, func(), error) {
	if id != "" {
		libraries, close, err := openExtraRemoteLibraries()
		clients := catalogPagers(libraries, provider)
		for _, client := range clients {
			if strings.EqualFold(client.CatalogSource().ID, id) {
				return client, close, nil
			}
		}
		close()
		if err != nil {
			return nil, nil, err
		}
	} else {
		switch provider {
		case "jellyfin":
			client, close, err := jellyfin.Open(os.Getenv("DJ_MORSECODE_JELLYFIN_URL"), os.Getenv("DJ_MORSECODE_JELLYFIN_USERNAME"), providerCredential("jellyfin"))
			if err != nil {
				return nil, nil, err
			}
			if client != nil {
				return client, close, nil
			}
		case "navidrome":
			client, close, err := navidrome.Open(os.Getenv("DJ_MORSECODE_NAVIDROME_URL"), providerCredential("navidrome"))
			if err != nil {
				return nil, nil, err
			}
			if client != nil {
				return client, close, nil
			}
		}
	}
	return nil, nil, errRemoteCatalogUnavailable
}

var errRemoteCatalogUnavailable = errors.New("the selected remote music library is unavailable")

func catalogPagers(libraries remoteLibraries, provider string) []remoteCatalogPager {
	var clients []remoteCatalogPager
	if provider == "jellyfin" || provider == "all" {
		for _, client := range libraries.Jellyfin {
			clients = append(clients, client)
		}
	}
	if provider == "navidrome" || provider == "all" {
		for _, client := range libraries.Navidrome {
			clients = append(clients, client)
		}
	}
	return clients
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
	const pageSize, maxTracks = 100, 200000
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
	if revisionClient != nil {
		revision = revisionClient.CatalogRevision(ctx)
		if skipUnchanged && revision != "" && revision == previous.Revision {
			report.Unchanged = len(previous.Tracks)
			return report, true, nil
		}
	}
	next := make(map[string][32]byte, len(previous.Tracks))
	checkpointPath := path + ".partial"
	offset := 0
	baselineJSON, _ := json.Marshal(previous.Tracks)
	baselineDigest := sha256.Sum256(baselineJSON)
	var owner *os.File
	if revision != "" {
		if err := os.MkdirAll(filepath.Dir(checkpointPath), 0700); err != nil {
			return report, false, err
		}
		owner, err = os.OpenFile(checkpointPath+".running", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return report, false, err
		}
		defer owner.Close()
		if err := unix.Flock(int(owner.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			return report, false, fmt.Errorf("a refresh is already running for this library")
		}
		defer unix.Flock(int(owner.Fd()), unix.LOCK_UN)
		checkpoint, e := readOptionalJSON[remoteCatalogCheckpoint](checkpointPath)
		if e == nil && checkpoint.Revision == revision && checkpoint.Baseline == baselineDigest &&
			checkpoint.Offset > 0 && checkpoint.Offset <= maxTracks && len(checkpoint.Tracks) == checkpoint.Offset && checkpoint.Offset%pageSize == 0 {
			offset, next = checkpoint.Offset, checkpoint.Tracks
		}
	}
	saveCheckpoint := func() error {
		if revision == "" || offset == 0 {
			return nil
		}
		return saveStateJSON(checkpointPath, remoteCatalogCheckpoint{revision, baselineDigest, offset, next})
	}
	for {
		items, size, err := client.CatalogTrackPage(ctx, offset, pageSize)
		if err != nil {
			return report, false, errors.Join(err, saveCheckpoint())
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
		if offset%(pageSize*25) == 0 {
			if err := saveCheckpoint(); err != nil {
				return report, false, err
			}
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
	if err == nil && revision != "" {
		if e := os.Remove(checkpointPath); e != nil && !os.IsNotExist(e) {
			err = e
		}
	}
	return report, false, err
}

type remoteCatalogCheckpoint struct {
	Revision string
	Baseline [32]byte
	Offset   int
	Tracks   map[string][32]byte
}
