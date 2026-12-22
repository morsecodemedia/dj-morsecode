package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadUserLyricsMatchesFilename(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DJ_MORSECODE_LRC_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "Artist - Track.lrc"), []byte("[00:01.00]Local line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if song, ok := LoadUserLyrics("Artist", "Track"); !ok || len(song.Timeline) == 0 {
		t.Fatalf("failed to load local synchronized lyrics: %+v", song)
	}
	for _, artist := range []string{"Other", "../Artist"} {
		if _, ok := LoadUserLyrics(artist, "Track"); ok {
			t.Fatalf("unexpected match for %q", artist)
		}
	}
}
