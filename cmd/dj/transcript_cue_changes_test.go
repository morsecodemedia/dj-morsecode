package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestSavedTranscriptCueChanges(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{ID: "ep", Source: source.Source{Kind: source.KindPodcast, URI: "feed"}}}
	dir, err := mediaBookmarksDir(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(filepath.Join(dir, "cue.json"), mediaBookmark{Name: "Cue", Position: time.Minute, Item: item}); err != nil {
		t.Fatal(err)
	}
	before := podcast.Transcript{Timed: true, Cues: []podcast.Cue{{Start: time.Minute, Text: "Remember this line."}}}
	changed := podcast.Transcript{Timed: true, Cues: []podcast.Cue{{Start: time.Minute + 10*time.Second, Text: "Remember this line."}}}
	got := savedTranscriptCueChanges(item, before, changed)
	if len(got) != 1 || got[0].Removed || got[0].New != time.Minute+10*time.Second {
		t.Fatalf("moved cue result: %+v", got)
	}
	got = savedTranscriptCueChanges(item, before, podcast.Transcript{})
	if len(got) != 1 || !got[0].Removed {
		t.Fatalf("removed cue result: %+v", got)
	}
}
