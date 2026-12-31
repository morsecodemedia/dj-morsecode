package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type MediaCatalog struct {
	ID        string
	Directory string
}

var _ source.CatalogProvider = MediaCatalog{}

func (c MediaCatalog) root() (string, error) {
	if strings.TrimSpace(c.Directory) == "" {
		return "", errors.New("set DJ_MORSECODE_MUSIC_DIR to a music folder")
	}
	absolute, err := filepath.Abs(c.Directory)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

func (c MediaCatalog) Items(ctx context.Context) ([]source.MediaItem, error) {
	root, err := c.root()
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("the music library path must be a directory")
	}

	var items []source.MediaItem
	partLists := make(map[string]map[string]int)
	var manifestErr error
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, visitErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if visitErr != nil {
			return visitErr
		}
		if entry.IsDir() {
			if manifest, err := AudiobookPartOrder(path); err == nil {
				partLists[path] = manifest
			} else if !errors.Is(err, os.ErrNotExist) {
				manifestErr = errors.Join(manifestErr, err)
			}
			return nil
		}
		if !entry.Type().IsRegular() || !isAudioFile(path) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		id := filepath.ToSlash(rel)
		kind := source.MediaTrack
		if strings.EqualFold(filepath.Ext(path), ".m4b") || partLists[filepath.Dir(path)][entry.Name()] > 0 {
			kind = source.MediaAudiobook
		}
		items = append(items, source.MediaItem{
			Kind: kind,
			Ref: source.ItemRef{
				Source: source.Source{Kind: source.KindLocal, ID: c.ID, URI: root},
				ID:     id, URI: path, Name: id,
			},
		})
		return nil
	})
	return items, errors.Join(err, manifestErr)
}

func (c MediaCatalog) PlaybackPath(item source.MediaItem) (string, error) {
	if (item.Kind != source.MediaTrack && item.Kind != source.MediaAudiobook) || item.Ref.Source.Kind != source.KindLocal {
		return "", errors.New("expected a local audio track")
	}
	root, err := c.root()
	if err != nil {
		return "", err
	}
	relative := filepath.FromSlash(item.Ref.ID)
	if item.Ref.Source.ID != c.ID || c.ID == "" && item.Ref.Source.URI != root || !filepath.IsLocal(relative) || !isAudioFile(relative) {
		return "", errors.New("track is outside the configured music library")
	}
	path := filepath.Join(root, relative)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if resolved != path {
		return "", errors.New("the library track is no longer a regular library path")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("the library track is not a regular file")
	}
	return resolved, nil
}

func isAudioFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".aac", ".aif", ".aiff", ".alac", ".flac", ".m4a", ".m4b", ".mp2", ".mp3", ".ogg", ".opus", ".wav", ".wma":
		return true
	default:
		return false
	}
}
