package library

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

var recordingLyricFileID = regexp.MustCompile(`(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)

// LoadLyricFolders reads user-supplied files only. The generic artist/title
// filename requires album and duration agreement to avoid version collisions.
func LoadLyricFolders(roots []string, id LyricIdentity) (music.Song, bool) {
	for _, root := range roots {
		if recordingLyricFileID.MatchString(id.RecordingID) {
			if song, ok := loadBoundedLyricFile(root, strings.ToLower(id.RecordingID)+".lrc"); ok {
				return song, true
			}
		}
		name := id.Artist + " - " + id.Title + ".lrc"
		if id.Artist == "" || id.Title == "" || id.Album == "" || id.Duration <= 0 {
			continue
		}
		song, ok := loadBoundedLyricFile(root, name)
		if ok && strings.EqualFold(strings.TrimSpace(song.Album), strings.TrimSpace(id.Album)) &&
			song.Duration > 0 && (song.Duration-id.Duration).Abs() <= 2*time.Second &&
			(song.Artist == "" || strings.EqualFold(strings.TrimSpace(song.Artist), strings.TrimSpace(id.Artist))) &&
			(song.Title == "" || strings.EqualFold(strings.TrimSpace(song.Title), strings.TrimSpace(id.Title))) {
			return song, true
		}
	}
	return music.Song{}, false
}

func LoadAdjacentLyrics(audioPath string) (music.Song, bool) {
	name := filepath.Base(audioPath)
	return loadBoundedLyricFile(filepath.Dir(audioPath), strings.TrimSuffix(name, filepath.Ext(name))+".lrc")
}

func loadBoundedLyricFile(root, name string) (music.Song, bool) {
	if root == "" || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return music.Song{}, false
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return music.Song{}, false
	}
	path := filepath.Join(root, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<10 {
		return music.Song{}, false
	}
	file, err := os.Open(path)
	if err != nil {
		return music.Song{}, false
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 256<<10)
	if err != nil {
		return music.Song{}, false
	}
	song := lyrics.FromString(string(data))
	return song, song.Lyrics != "" || len(song.Timeline) > 0
}
