package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestQueueHandoffWaitsForOwnerCheckpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	item := source.MediaItem{Kind: source.MediaTrack, Title: "Fixture", Ref: source.ItemRef{Source: source.Source{Kind: source.KindLocal, URI: "/music"}, ID: "fixture.wav", URI: "/music/fixture.wav"}}
	sender := model{QueueOwnerID: "sender", MediaQueuePath: path, PlayingFromQueue: true, PlayingEntryID: 6, SourceMedia: item}
	receiver := model{QueueOwnerID: "receiver", MediaQueuePath: path}
	now := time.Now()
	if err := saveStateJSON(sender.queueOwnerPath(), queueOwner{ID: sender.QueueOwnerID, Item: item, Position: time.Second, Updated: now}); err != nil {
		t.Fatal(err)
	}
	receiver = receiver.takeOverQueue()
	owner, err := readOptionalJSON[queueOwner](receiver.queueOwnerPath())
	if err != nil || !receiver.QueueHandoffPending || owner.ID != "sender" || owner.HandoffTo != "receiver" {
		t.Fatalf("request=%+v, pending %t, err %v", owner, receiver.QueueHandoffPending, err)
	}
	_, stopped := sender.syncQueueOwner(playbackSnapshot{Valid: true, RootID: 6, Position: 9 * time.Second}, time.Now())
	owner, err = readOptionalJSON[queueOwner](receiver.queueOwnerPath())
	if err != nil || !stopped || owner.ID != "receiver" || owner.Position != 9*time.Second || !owner.AwaitingStart {
		t.Fatalf("acknowledged=%+v, stopped %t, err %v", owner, stopped, err)
	}
	receiver = receiver.refreshQueueHandoff(time.Now())
	owner, err = readOptionalJSON[queueOwner](receiver.queueOwnerPath())
	if err != nil || receiver.QueueHandoffPending || owner.ID != "receiver" || owner.Position != 9*time.Second {
		t.Fatalf("unavailable player lost checkpoint: %+v, %v", owner, err)
	}
}
