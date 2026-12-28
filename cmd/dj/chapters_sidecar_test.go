package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadLocalAudiobookChapters(t *testing.T) {
	media := filepath.Join(t.TempDir(), "book.m4b")
	fixture, err := os.ReadFile("testdata/audiobook.chapters.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(media+".chapters.json", fixture, 0600); err != nil {
		t.Fatal(err)
	}
	chapters, err := readLocalAudiobookChapters(media)
	if err != nil {
		t.Fatal(err)
	}
	if len(chapters) != 2 || chapters[0].Title != "Introduction" || chapters[1].Start != 42500*time.Millisecond {
		t.Fatalf("unexpected chapters: %#v", chapters)
	}
}

func TestReadLocalAudiobookChaptersRejectsUnsorted(t *testing.T) {
	media := filepath.Join(t.TempDir(), "book.m4b")
	if err := os.WriteFile(media+".chapters.json", []byte(`{"chapters":[{"startTime":3,"title":"Later"},{"startTime":0,"title":"First"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalAudiobookChapters(media); err == nil {
		t.Fatal("expected unsorted chapters to fail")
	}
}
