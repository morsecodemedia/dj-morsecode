package library

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const LyricImportLimit = 256 << 10

type LyricOverride struct {
	Content string
	Offset  time.Duration
}

func (o LyricOverride) Song() music.Song {
	song := lyrics.FromString(strings.TrimPrefix(o.Content, "\ufeff"))
	for i := range song.Timeline {
		song.Timeline[i].Time = max(0, song.Timeline[i].Time+o.Offset)
	}
	slices.SortStableFunc(song.Timeline, func(a, b music.Cue) int {
		if a.Time < b.Time {
			return -1
		}
		if a.Time > b.Time {
			return 1
		}
		return 0
	})
	return song
}

func LyricOverridePath(artist, title string) (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(strings.TrimSpace(artist)+"\x00"+strings.TrimSpace(title))))
	return filepath.Join(root, "dj-morsecode", "lyric-overrides", name), nil
}

func loadLyricOverride(artist, title string) (music.Song, bool) {
	path, err := LyricOverridePath(artist, title)
	if err != nil {
		return music.Song{}, false
	}
	file, err := os.Open(path)
	if err != nil {
		return music.Song{}, false
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 2<<20)
	var override LyricOverride
	if err != nil || json.Unmarshal(data, &override) != nil || len(override.Content) > LyricImportLimit ||
		override.Offset < -time.Minute || override.Offset > time.Minute {
		return music.Song{}, false
	}
	song := override.Song()
	return song, song.Lyrics != "" || len(song.Timeline) > 0
}
