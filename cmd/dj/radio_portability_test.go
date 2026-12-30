package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestRadioLyricTraceOmitsTrackAndEndpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.jsonl")
	trace, err := openRadioLyricTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	m := model{CurrentStationID: "secret-station", StationEndpoint: "https://example.test/secret-endpoint", LastTrack: "secret-track", RadioTrackGeneration: 1}
	trace.transition(model{}, m, time.Now())
	if err := trace.close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("track boundary")) || bytes.Contains(data, []byte("secret")) {
		t.Fatalf("%s %v", data, err)
	}
}

func TestPublisherCheckExplainsStaleAndRepeatedAirings(t *testing.T) {
	now := time.Now().UTC()
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture", Title: "Synthetic"}
	for _, name := range []string{"stale", "repeat", "different"} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				start, title := now.Add(-time.Minute), "Synthetic"
				if name == "stale" {
					start = now.Add(-30 * time.Minute)
				}
				if name == "different" {
					title = "Other"
				}
				fmt.Fprintf(w, `{"id":"fixture","songs":[{"artist":"Fixture","title":%q,"date":"%d"}`, title, start.Unix())
				if name == "repeat" {
					fmt.Fprintf(w, `,{"artist":"Fixture","title":"Synthetic","date":"%d"}`, start.Add(-time.Minute).Unix())
				}
				fmt.Fprint(w, "]}")
			}))
			defer server.Close()
			got, ok := readSomaRadioPlay(context.Background(), server.Client(), server.URL+"/songs/fixture.json", item, now)
			if ok || !strings.Contains(got.Rejection, name) {
				t.Fatalf("rejection=%q ok=%t", got.Rejection, ok)
			}
		})
	}
}

func TestScheduleSkipLeavesFollowingRecurrence(t *testing.T) {
	from := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	rule := djScheduleRule{Set: "Fixture", Days: []string{"Wed"}, At: "12:00", Skipped: []time.Time{from.Add(2 * time.Hour)}}
	got, ok := nextDJOccurrence(rule, from)
	if !ok || !got.Equal(from.AddDate(0, 0, 7).Add(2*time.Hour)) {
		t.Fatal(got, ok)
	}
}

func TestListeningEditionRoundTripPreservesCollectionDependencies(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Fixture", Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: "https://example.test/feed"}, ID: "fixture"}}
	transcriptPath, _ := localTranscriptPath(item)
	if err := saveStateJSON(transcriptPath, podcast.Transcript{Cues: []podcast.Cue{{Text: "Local fixture"}}}); err != nil {
		t.Fatal(err)
	}
	mark := mediaBookmark{Name: "Fixture", Position: time.Second, End: 2 * time.Second, Item: item, File: "fixture.json"}
	markDir, _ := mediaBookmarksDir(item)
	if err := saveStateJSON(filepath.Join(markDir, mark.File), mark); err != nil {
		t.Fatal(err)
	}
	collectionDir, _ := savedMomentCollectionsDir()
	group := savedMomentCollection{Name: "Fixture collection", Moments: []string{savedMomentCollectionID(mark)}}
	if err := saveSavedMomentCollection(collectionDir, group, []mediaBookmark{mark}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "editions.json")
	if err := transferListeningEditions(file, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	setStationImportConfig(t)
	if err := transferListeningEditions(file, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := readLocalTranscript(item); len(got.Cues) != 1 || got.Cues[0].Text != "Local fixture" {
		t.Fatal(got)
	}
	dir, _ := savedMomentCollectionsDir()
	values, err := readSavedMomentCollections(dir)
	if err != nil || len(values) != 1 || len(values[0].Moments) != 1 {
		t.Fatalf("%v %v", values, err)
	}
}

func TestBookMigrationAppliesProgressCompletionAndMomentsTogether(t *testing.T) {
	setStationImportConfig(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DJ_MORSECODE_MUSIC_DIR", root)
	index := make(map[string]cachedLocalTrack)
	item := func(book, part string) source.MediaItem {
		id := book + "/" + part + ".m4b"
		path := filepath.Join(root, id)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("local fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".chapters.json", []byte(`{"chapters":[{"startTime":0,"title":"Start"}]}`), 0600); err != nil {
			t.Fatal(err)
		}
		result := source.MediaItem{Kind: source.MediaAudiobook, Duration: time.Minute, Title: part, Ref: source.ItemRef{ID: id, URI: path, Source: source.Source{Kind: source.KindLocal, URI: root}}}
		index[path] = cachedLocalTrack{Item: result}
		return result
	}
	old := []source.MediaItem{item("old", "01"), item("old", "02")}
	next := []source.MediaItem{item("next", "01"), item("next", "02")}
	if err := saveStateJSON(localIndexPath(), index); err != nil {
		t.Fatal(err)
	}
	oldGroup := localBookGroup(old, old[0])
	newGroup := localBookGroup(next, next[0])
	checkpoints, _ := bookProgressPath()
	if err := saveStateJSON(checkpoints, map[string]audiobookPartProgress{oldGroup.Key: {Checkpoint: old[1].Ref.ID, Completed: map[string]time.Time{old[0].Ref.ID: time.Now()}}}); err != nil {
		t.Fatal(err)
	}
	progress, _, err := openMediaProgress()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(progress, map[string]time.Duration{progressKey(old[1]): 3 * time.Second}); err != nil {
		t.Fatal(err)
	}
	dir, _ := mediaBookmarksDir(old[1])
	if err := saveStateJSON(filepath.Join(dir, "fixture.json"), mediaBookmark{Name: "Fixture", Position: time.Second, Item: old[1]}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "plan.json")
	if err := saveAudiobookBookPlan(mediaBookmarkItemKey(old[0]), mediaBookmarkItemKey(next[0]), file, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := applyAudiobookBookPlan(file, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	books, err := readAudiobookPartProgress(checkpoints)
	if err != nil || books[newGroup.Key].Checkpoint != next[1].Ref.ID || books[newGroup.Key].Completed[next[0].Ref.ID].IsZero() {
		t.Fatalf("%v %v", books, err)
	}
	positions, err := readMediaProgress(progress)
	if err != nil || positions[progressKey(next[1])] != 3*time.Second {
		t.Fatalf("%v %v", positions, err)
	}
	target, _ := mediaBookmarksDir(next[1])
	marks, err := readMediaBookmarks(target)
	if err != nil || len(marks) != 1 || marks[0].Item != next[1] {
		t.Fatalf("%v %v", marks, err)
	}
}
