package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
)

func TestReindexLibraryRootPlanAndApply(t *testing.T) {
	root := t.TempDir()
	media := filepath.Join(root, "one.mp3")
	if err := os.WriteFile(media, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Setenv("DJ_MORSECODE_MUSIC_ROOTS", `{"fixture":"`+root+`"}`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	index := localIndexPath()
	if err := saveStateJSON(index, map[string]cachedLocalTrack{}); err != nil {
		t.Fatal(err)
	}
	report, err := ReindexLibraryRoot(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Added != 1 || report.Changed != 0 || report.Removed != 0 || report.Unchanged != 0 {
		t.Fatalf("plan report: %+v", report)
	}
	if len(loadLocalIndex(index)) != 0 {
		t.Fatal("plan modified index")
	}
	report, err = ReindexLibraryRoot(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	if report.Added != 1 || len(loadLocalIndex(index)) != 1 {
		t.Fatalf("apply report/index: %+v", report)
	}
	if _, err := (library.MediaCatalog{Directory: root}).Items(context.Background()); err != nil {
		t.Fatal(err)
	}
}
