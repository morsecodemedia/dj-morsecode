package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestNamedQueueSnapshotFixtureListAndReviewedRestore(t *testing.T) {
	dir := t.TempDir()
	fixture, err := os.ReadFile("testdata/named-queue-snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected namedQueueSnapshot
	if err := json.Unmarshal(fixture, &expected); err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(dir, "snapshot-fixture.json")
	if err := os.WriteFile(fixturePath, fixture, 0600); err != nil {
		t.Fatal(err)
	}
	listed, err := listNamedQueueSnapshots(dir)
	if err != nil || len(listed) != 1 || listed[0].QueueName != "Road Trip" {
		t.Fatalf("list: %#v, %v", listed, err)
	}
	current := namedQueue{Name: "Road Trip", Items: []source.MediaItem{{Kind: source.MediaTrack, Title: "Current"}}}
	if err := saveStateJSON(filepath.Join(dir, current.filename()), current); err != nil {
		t.Fatal(err)
	}
	if err := restoreNamedQueueSnapshot(dir, fixturePath, current); err != nil {
		t.Fatal(err)
	}
	queues, err := readNamedQueues(dir)
	if err != nil || len(queues) != 1 || queues[0].Items[0].Title != "Fixture Song" {
		t.Fatalf("restore: %#v, %v", queues, err)
	}
	_ = time.UTC
}

func TestSnapshotNamedQueueAndRejectStaleRestore(t *testing.T) {
	dir := t.TempDir()
	before := namedQueue{Name: "Road Trip", Items: []source.MediaItem{{Kind: source.MediaTrack, Title: "Before"}}}
	if err := saveStateJSON(filepath.Join(dir, before.filename()), before); err != nil {
		t.Fatal(err)
	}
	path, err := snapshotNamedQueue(dir, before.Name, before, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Fatal("snapshot path empty")
	}
	after := namedQueue{Name: before.Name, Items: []source.MediaItem{{Kind: source.MediaTrack, Title: "Changed"}}}
	if err := saveStateJSON(filepath.Join(dir, before.filename()), after); err != nil {
		t.Fatal(err)
	}
	if err := restoreNamedQueueSnapshot(dir, path, before); err == nil {
		t.Fatal("stale review unexpectedly restored")
	}
}
