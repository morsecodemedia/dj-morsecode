package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMediaCatalogFiltersFilesAndChecksReplayPath(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Artist", "Album")
	if err := os.MkdirAll(album, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Song.WAV", "Cover.jpg", "mix.m3u"} {
		if err := os.WriteFile(filepath.Join(album, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	catalog := MediaCatalog{Directory: root}
	items, err := catalog.Items(context.Background())
	if err != nil || len(items) != 1 || items[0].Ref.ID != "Artist/Album/Song.WAV" {
		t.Fatalf("unexpected media catalog: %+v, %v", items, err)
	}
	path, err := catalog.PlaybackPath(items[0])
	if err != nil || filepath.Base(path) != "Song.WAV" {
		t.Fatalf("legitimate track cannot be opened: %q, %v", path, err)
	}
	bad := items[0]
	bad.Ref.ID = "../outside.wav"
	if _, err := catalog.PlaybackPath(bad); err == nil {
		t.Fatal("allowed a path outside the configured library")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.PlaybackPath(items[0]); err == nil {
		t.Fatal("missing historical file was treated as playable")
	}
}
