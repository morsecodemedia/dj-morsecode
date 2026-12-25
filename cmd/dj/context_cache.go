package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	trackcontext "github.com/morsecodemedia/dj-morsecode/internal/context"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

var contextCacheProviders = []string{"musicbrainz", "musicbrainz-artists", "lastfm"}

type diskContextProvider struct {
	Name     string
	Provider trackcontext.Provider
}

type contextCacheEntry struct {
	Saved   time.Time
	Context metadata.TrackContext
}

func contextCacheFolder(name string) (string, error) {
	if !slices.Contains(contextCacheProviders, name) {
		return "", fmt.Errorf("unknown enrichment cache provider %q", name)
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "dj-morsecode", "enrichment", name), nil
}

func contextCacheBudget() int64 {
	mib, err := strconv.Atoi(strings.TrimSpace(os.Getenv("DJ_MORSECODE_ENRICHMENT_CACHE_MIB")))
	if err != nil || mib < 1 || mib > 512 {
		mib = 24
	}
	return int64(mib) << 20
}

func (p diskContextProvider) Contextualize(ctx context.Context, track metadata.CanonicalTrack) (metadata.TrackContext, bool, error) {
	dir, err := contextCacheFolder(p.Name)
	if err != nil {
		return p.Provider.Contextualize(ctx, track)
	}
	key, _ := json.Marshal(track)
	path := filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256(key)))
	if info, err := os.Stat(path); err == nil && info.Size() < 256<<10 {
		entry, err := readOptionalJSON[contextCacheEntry](path)
		if err == nil && !entry.Saved.IsZero() && time.Since(entry.Saved) < 30*24*time.Hour {
			return entry.Context, true, nil
		}
	}
	result, ok, err := p.Provider.Contextualize(ctx, track)
	if err == nil && ok {
		entry := contextCacheEntry{time.Now(), result}
		if data, e := json.Marshal(entry); e == nil && len(data) < 256<<10 {
			_ = withFileLock(filepath.Join(dir, "cache.lock"), func() error {
				if err := saveStateJSON(path, entry); err != nil {
					return err
				}
				return maintainContextCache(dir, contextCacheBudget(), false)
			})
		}
	}
	return result, ok, err
}

type contextCacheFile struct {
	Name     string
	Size     int64
	Modified time.Time
}

func listContextCache(dir string) ([]contextCacheFile, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []contextCacheFile
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		files = append(files, contextCacheFile{entry.Name(), info.Size(), info.ModTime()})
	}
	return files, nil
}

func maintainContextCache(dir string, budget int64, clear bool) error {
	files, err := listContextCache(dir)
	if err != nil {
		return err
	}
	slices.SortFunc(files, func(a, b contextCacheFile) int {
		return cmp.Or(a.Modified.Compare(b.Modified), cmp.Compare(a.Name, b.Name))
	})
	var total int64
	for _, file := range files {
		total += file.Size
	}
	for _, file := range files {
		if clear || total > budget || time.Since(file.Modified) > 30*24*time.Hour {
			if err := os.Remove(filepath.Join(dir, file.Name)); err != nil && !os.IsNotExist(err) {
				return err
			}
			total -= file.Size
		}
	}
	return nil
}

func reportContextCache(out io.Writer) error {
	for _, name := range contextCacheProviders {
		dir, err := contextCacheFolder(name)
		if err != nil {
			return err
		}
		files, err := listContextCache(dir)
		if err != nil {
			return err
		}
		var size int64
		for _, file := range files {
			size += file.Size
		}
		fmt.Fprintf(out, "%s · %d entries · %.2f MiB / %.2f MiB\n", name, len(files), float64(size)/(1<<20), float64(contextCacheBudget())/(1<<20))
	}
	return nil
}

func clearContextCache(name string, input io.Reader, out io.Writer) error {
	dir, err := contextCacheFolder(name)
	if err != nil {
		return err
	}
	files, err := listContextCache(dir)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Clear %d cached %s records? The next play can look them up again.\n", len(files), name)
	approved, err := confirmTransfer(input, out)
	if err != nil || !approved {
		return err
	}
	return withFileLock(filepath.Join(dir, "cache.lock"), func() error { return maintainContextCache(dir, 0, true) })
}
