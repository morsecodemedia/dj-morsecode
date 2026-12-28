package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

const lyricMissTTL = 10 * time.Minute
const lyricMissLimit = 256

func lyricMissPath() (string, error) {
	root, err := os.UserCacheDir()
	return filepath.Join(root, "dj-morsecode", "lyric-misses.json"), err
}

func lyricMissKeys(artist, title, album string, duration time.Duration) (string, string) {
	family := metadata.EnrichmentCacheKey(artist, title)
	version := metadata.EnrichmentCacheKey(album, duration.Round(time.Second).String())
	return family, family + "." + version
}

func hasRecentLyricMiss(key string, now time.Time) bool {
	path, err := lyricMissPath()
	if err != nil {
		return false
	}
	entries, err := readOptionalJSON[map[string]time.Time](path)
	stamp := entries[key]
	return err == nil && !stamp.IsZero() && !stamp.After(now) && now.Sub(stamp) < lyricMissTTL
}

func rememberLyricMiss(key string, now time.Time) {
	path, err := lyricMissPath()
	if err != nil {
		return
	}
	_ = withStateLock(path, func() error {
		entries, err := readOptionalJSON[map[string]time.Time](path)
		if err != nil {
			return err
		}
		if entries == nil {
			entries = make(map[string]time.Time)
		}
		maps.DeleteFunc(entries, func(_ string, stamp time.Time) bool { return stamp.After(now) || now.Sub(stamp) >= lyricMissTTL })
		entries[key] = now
		if len(entries) > lyricMissLimit {
			keys := slices.Collect(maps.Keys(entries))
			slices.SortFunc(keys, func(a, b string) int { return entries[a].Compare(entries[b]) })
			for _, old := range keys[:len(entries)-lyricMissLimit] {
				delete(entries, old)
			}
		}
		return saveStateJSON(path, entries)
	})
}

func clearLyricMisses(artist, title string, out io.Writer) error {
	family, _ := lyricMissKeys(artist, title, "", 0)
	path, err := lyricMissPath()
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		entries, err := readOptionalJSON[map[string]time.Time](path)
		if err != nil {
			return err
		}
		maps.DeleteFunc(entries, func(key string, _ time.Time) bool { return strings.HasPrefix(key, family+".") })
		if err := saveStateJSON(path, entries); err != nil {
			return err
		}
		fmt.Fprintln(out, "Cleared cached radio lyric misses for that title. The next lookup will ask the provider again.")
		return nil
	})
}
