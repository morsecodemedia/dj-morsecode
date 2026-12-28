package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestRecoveryCanRestoreOnlySelectedFile(t *testing.T) {
	setStationImportConfig(t)
	shortcuts, _ := appConfigPath("shortcuts.json")
	queue, _ := appConfigPath("media-queue.json")
	if err := saveStateJSON(shortcuts, []shortcutBinding{{Key: "f2", Command: "queue"}}); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(queue, queueState{Upcoming: []source.MediaItem{roadmapMedia("original.wav")}}); err != nil {
		t.Fatal(err)
	}
	if err := saveRecovery("test"); err != nil {
		t.Fatal(err)
	}
	dir, _ := appConfigPath("recovery")
	names, err := recoveryNames(dir)
	if err != nil || len(names) != 1 {
		t.Fatalf("snapshots %v, %v", names, err)
	}
	if err := saveStateJSON(queue, queueState{Upcoming: []source.MediaItem{roadmapMedia("later.wav")}}); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(shortcuts, []shortcutBinding{}); err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	if err := restoreRecovery(names[0], strings.NewReader("yes\n"), &preview, "shortcuts.json"); err != nil {
		t.Fatal(err)
	}
	bindings, _ := readOptionalJSON[[]shortcutBinding](shortcuts)
	current, _ := readQueueState(queue)
	if len(bindings) != 1 || len(current.Upcoming) != 1 || current.Upcoming[0].Ref.ID != "later.wav" || strings.Contains(preview.String(), "media-queue") {
		t.Fatalf("partial recovery failed: %v, %v, %s", bindings, current, preview.String())
	}
}

func TestQueueOwnershipRejectsCompetingAdvanceAndTransfersCheckpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	item := roadmapMedia("example.wav")
	one := model{QueueOwnerID: "first", MediaQueuePath: path}
	two := model{QueueOwnerID: "second", MediaQueuePath: path}
	one = one.claimQueue(false, func(m model, _ queueOwner) model {
		m.PlayingFromQueue = true
		m.PendingMedia = item
		m.PendingMediaOffset = 27 * time.Second
		return m
	})
	called := false
	two = two.claimQueue(false, func(m model, _ queueOwner) model { called = true; return m })
	if called || !strings.Contains(two.PlaybackStatus, "another terminal") {
		t.Fatal("competing advance was not blocked")
	}
	two = two.claimQueue(true, func(m model, owner queueOwner) model {
		if owner.Item != item || owner.Position != 27*time.Second {
			t.Fatalf("handoff lost checkpoint: %+v", owner)
		}
		m.PlayingFromQueue = true
		m.PendingMedia, m.PendingMediaOffset = owner.Item, owner.Position
		return m
	})
	if _, moved := one.syncQueueOwner(playbackSnapshot{}, time.Now()); !moved {
		t.Fatal("previous terminal kept ownership")
	}
	if !two.PlayingFromQueue {
		t.Fatal("new terminal did not take ownership")
	}
}

func TestListeningPackRestoresSmartQueueThroughReviewedImport(t *testing.T) {
	setStationImportConfig(t)
	root := t.TempDir()
	dir, _ := djSetFolder()
	set := savedDJSet{Name: "Fixture pack", VibeID: radio.Presets[0].ID, Length: setDurations[0], Stages: [3]int{2, 3, 4}}
	set.Custom[0] = djSetStage{Minutes: 10, MinEnergy: 2, MaxEnergy: 3, Queue: "Unheard", QueueKind: "smart"}
	if err := saveStateJSON(filepath.Join(dir, set.filename()), set); err != nil {
		t.Fatal(err)
	}
	rules, _ := smartQueuePath()
	if err := saveStateJSON(rules, []smartQueueRule{{Name: "Unheard", Genre: "Jazz"}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "pack.json")
	if err := exportListeningPack(set.Name, path); err != nil {
		t.Fatal(err)
	}
	setStationImportConfig(t)
	if err := importState(path, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	dir, _ = djSetFolder()
	sets, err := readSavedDJSets(dir)
	rules, _ = smartQueuePath()
	got, _ := readOptionalJSON[[]smartQueueRule](rules)
	if err != nil || len(sets) != 1 || len(got) != 1 || got[0].Genre != "Jazz" {
		t.Fatalf("restored %v and %v: %v", sets, got, err)
	}
}

func TestSetStageBroadcastUsesFreshFollowedAiring(t *testing.T) {
	setStationImportConfig(t)
	station := radio.Station{ID: "broadcast-fixture", Name: "Broadcast fixture", StreamURL: "https://example.org/live", ScheduleURL: "https://example.org/schedule.json"}
	before := radio.Stations
	radio.Stations = []radio.Station{station}
	t.Cleanup(func() { radio.Stations = before })
	const title = "Fixture show"
	path, _ := followedRadioPath()
	if err := saveStateJSON(path, []followedRadioShow{{StationID: station.ID, Title: title}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	path, _ = scheduleCachePath(guideScheduleURL(station), true)
	schedule := cachedRadioSchedule{Checked: now, Data: stationSchedule{Programs: []radioProgram{
		{Title: title, Start: now.Add(-time.Hour), End: now.Add(13 * time.Minute)},
	}}}
	if err := saveStateJSON(path, schedule); err != nil {
		t.Fatal(err)
	}
	m := model{DJSet: djSet{Custom: [3]djSetStage{1: {ShowStation: station.ID, ShowTitle: title}}}}
	chosen, _, remaining, found := m.stageBroadcast(1, now)
	if !found || chosen.ID != station.ID || remaining != 13*time.Minute {
		t.Fatalf("airing selection = %v, %v, %v", chosen.ID, remaining, found)
	}
	m.ProgrammingControls.Stations = []string{station.ID}
	if _, _, _, found := m.stageBroadcast(1, now); found {
		t.Fatal("broadcast ignored session exclusion")
	}
	m.ProgrammingControls.Stations = nil
	schedule.Checked = now.Add(-13 * time.Hour)
	if err := saveStateJSON(path, schedule); err != nil {
		t.Fatal(err)
	}
	if _, _, _, found := m.stageBroadcast(1, now); found {
		t.Fatal("broadcast used a stale schedule")
	}
}
