package library

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

// LoadUserLyrics looks up an explicitly managed Artist - Title.lrc file.
func LoadUserLyrics(artist, title string) (music.Song, bool) {
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	if artist != "" && title != "" {
		if song, ok := loadLyricOverride(artist, title); ok {
			return song, true
		}
	}
	name := artist + " - " + title + ".lrc"
	if artist == "" || title == "" || !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\") {
		return music.Song{}, false
	}
	dir := os.Getenv("DJ_MORSECODE_LRC_DIR")
	if dir == "" {
		root, err := os.UserConfigDir()
		if err != nil {
			return music.Song{}, false
		}
		dir = filepath.Join(root, "dj-morsecode", "lyrics")
	}
	song, err := lyrics.LoadSong(filepath.Join(dir, name))
	return song, err == nil && (len(song.Lyrics) > 0 || len(song.Timeline) > 0)
}
