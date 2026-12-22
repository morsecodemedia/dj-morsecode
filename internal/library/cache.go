package library

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

type LyricVersion struct {
	Artist, Title, Album string
	Duration             time.Duration
}

func (v LyricVersion) keyTitle() string {
	return normalizeCacheValue(v.Title) + "\x00" + normalizeCacheValue(v.Album) + "\x00" + v.Duration.Round(time.Second).String()
}

func (v LyricVersion) Load() (music.Song, bool) {
	return LoadCached(v.Artist, v.keyTitle())
}

func (v LyricVersion) Store(content string) {
	_, _ = Store(v.Artist, v.keyTitle(), content)
}

func (v LyricVersion) Restore() error {
	path, err := v.rejectionPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (v LyricVersion) Choose(content string) error {
	if _, err := Store(v.Artist, v.keyTitle(), content); err != nil {
		return err
	}
	return v.Restore()
}

func (v LyricVersion) rejectionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dj-morsecode", "rejected-lyrics", cacheKey(v.Artist, v.keyTitle())), nil
}

func (v LyricVersion) Rejected() bool {
	path, err := v.rejectionPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func (v LyricVersion) Reject() error {
	path, err := v.rejectionPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, nil, 0o600)
}

func cachePath(
	root string,
	artist string,
	title string,
) string {

	key := cacheKey(
		artist,
		title,
	)

	return filepath.Join(
		root,
		"lyrics",
		key+".lrc",
	)

}

func cacheKey(
	artist string,
	title string,
) string {

	artist = normalizeCacheValue(artist)
	title = normalizeCacheValue(title)

	hash := sha256.Sum256(
		[]byte(artist + "\x00" + title),
	)

	return hex.EncodeToString(hash[:])

}

func normalizeCacheValue(value string) string {

	return strings.ToLower(
		strings.TrimSpace(value),
	)

}

func CacheRoot() (string, error) {

	root, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf(
			"resolve user cache directory: %w",
			err,
		)
	}

	return filepath.Join(
		root,
		"dj-morsecode",
	), nil

}

func StoreAt(
	root string,
	artist string,
	title string,
	content string,
) (string, error) {

	path := cachePath(
		root,
		artist,
		title,
	)

	err := os.MkdirAll(
		filepath.Dir(path),
		0o755,
	)
	if err != nil {
		return "", fmt.Errorf(
			"create lyrics cache directory: %w",
			err,
		)
	}

	err = os.WriteFile(
		path,
		[]byte(content),
		0o644,
	)
	if err != nil {
		return "", fmt.Errorf(
			"write cached lyrics: %w",
			err,
		)
	}

	return path, nil

}

func LoadCachedAt(
	root string,
	artist string,
	title string,
) (music.Song, bool) {

	path := cachePath(
		root,
		artist,
		title,
	)

	song, err := lyrics.LoadSong(path)
	if err != nil {
		return music.Song{}, false
	}

	return song, len(song.Lyrics) > 0 || len(song.Timeline) > 0

}

func Store(
	artist string,
	title string,
	content string,
) (string, error) {

	root, err := CacheRoot()
	if err != nil {
		return "", err
	}

	return StoreAt(
		root,
		artist,
		title,
		content,
	)

}

func LoadCached(
	artist string,
	title string,
) (music.Song, bool) {

	root, err := CacheRoot()
	if err != nil {
		return music.Song{}, false
	}

	return LoadCachedAt(
		root,
		artist,
		title,
	)

}
