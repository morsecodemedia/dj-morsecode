package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestRadioInterludeOffersReturnOnlyAtQueueEnd(t *testing.T) {
	item := source.MediaItem{Kind: source.MediaTrack, Ref: source.ItemRef{Source: source.Source{Kind: source.KindLocal}, ID: "fixture.wav", Name: "Fixture"}}
	m := model{PlayingEntryID: 7, SourceMedia: item, PlayingFromQueue: true, RadioInterlude: radioInterlude{StationID: "z100"}}
	snapshot := playbackSnapshot{IsIdle: true}
	snapshot.MediaEnd.RootID = 7
	snapshot.MediaEnd.Reason = "eof"
	snapshot.MediaEnd.Played = true
	timer := m
	timer.SleepTimer.RootID = 7
	next, ok := m.reconcileMediaEnd(snapshot)
	if !ok || !next.RadioInterlude.Ready || !slices.Contains(next.homeLabels(), "Resume radio") {
		t.Fatal("radio return is unavailable after queue completion")
	}
	next, _ = timer.reconcileMediaEnd(snapshot)
	if next.RadioInterlude.Ready || next.RadioInterlude.StationID != "" {
		t.Fatal("sleep timer left a radio return pending")
	}
}

func TestHomeLayoutPersistsAndAllowsHiddenCommandsInPalette(t *testing.T) {
	setStationImportConfig(t)
	m := model{}.openHomeLayout()
	m = m.updateHomeLayout(" ").updateHomeLayout("down").updateHomeLayout("p").updateHomeLayout("s")
	layout, err := readHomeLayout()
	if err != nil {
		t.Fatal(err)
	}
	reopened := model{HomeLayout: layout}
	home := reopened.homeLabels()
	if home[0] != "Set a mood" || slices.Contains(home, "Pick a vibe") {
		t.Fatalf("layout not restored: %v", home)
	}
	if !slices.ContainsFunc(reopened.paletteCommands(), func(c paletteCommand) bool { return c.Label == "Pick a vibe" }) {
		t.Fatal("hiding the Home action removed its palette entry")
	}
}

func TestCustomSetStageLengthsAndCollectionSurviveCheckpoint(t *testing.T) {
	setStationImportConfig(t)
	dir, _ := stationCollectionsDir()
	collection := stationCollection{Name: "Night", IDs: []string{"z100"}}
	if err := saveStateJSON(filepath.Join(dir, collection.key()+".json"), collection); err != nil {
		t.Fatal(err)
	}
	custom := [3]djSetStage{{Minutes: 2, MinEnergy: 1, MaxEnergy: 5, Collection: collection.key()}, {Minutes: 7, MinEnergy: 2, MaxEnergy: 4}, {Minutes: 3, MinEnergy: 1, MaxEnergy: 3}}
	id := radio.Presets[0].ID
	state := djSetProgress{VibeID: id, Duration: 15 * time.Minute, Elapsed: 3 * time.Minute, Phase: 1, Stages: [3]int{1, 3, 2}, Custom: custom}
	path, _, _ := openDJSetProgress()
	if err := saveStateJSON(path, state); err != nil {
		t.Fatal(err)
	}
	_, reopened, err := openDJSetProgress()
	if err != nil || reopened.length() != 12*time.Minute || reopened.Custom != custom {
		t.Fatalf("unexpected checkpoint: %+v, %v", reopened, err)
	}
	set := djSet{Intent: radio.VibeIntent(radio.Presets[0]), Custom: reopened.Custom}
	intent, ok := set.stageIntent(0)
	if !ok || !slices.Equal(intent.Criteria.StationIDs, collection.IDs) || set.phaseAt(reopened.Elapsed) != 1 {
		t.Fatal("custom stage lost collection or phase after restart")
	}
}

func TestNamedLocalLibraryKeepsProgressAfterMoving(t *testing.T) {
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, "fixture.wav"), smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	m := model{MusicRoots: map[string]string{"personal": old}}
	items, err := m.discoverLocalItems(t.Context())
	if err != nil || len(items) != 1 {
		t.Fatalf("initial library: %v, %v", items, err)
	}
	before := items[0]
	next := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(old, next); err != nil {
		t.Fatal(err)
	}
	reopened := model{MusicRoots: map[string]string{"personal": next}}
	items, err = reopened.discoverLocalItems(t.Context())
	if err != nil || len(items) != 1 || progressKey(items[0]) != progressKey(before) {
		t.Fatalf("moved library: %v, %v", items, err)
	}
	if _, err := reopened.localPlaybackPath(before); err != nil {
		t.Fatal(err)
	}
}

func TestPortableRecentCollectionsRestoreToFreshProfile(t *testing.T) {
	setStationImportConfig(t)
	stationDir, _ := stationCollectionsDir()
	collection := stationCollection{Name: "Work", IDs: []string{"z100"}}
	if err := saveStateJSON(filepath.Join(stationDir, collection.key()+".json"), collection); err != nil {
		t.Fatal(err)
	}
	linkDir, _ := musicLinksDir()
	group := musicLinkGroup{Name: "Work links", URLs: []string{"https://open.spotify.com/track/6xLRN5wfYZinAge6lRCwWK"}}
	if err := saveStateJSON(filepath.Join(linkDir, "collections.json"), []musicLinkGroup{group}); err != nil {
		t.Fatal(err)
	}
	recapPath, _ := recapFilePath()
	if err := saveStateJSON(recapPath, []setRecap{{Name: "Work set", FinishedAt: time.Now(), Complete: true, Visits: []setVisit{{StationID: "z100"}}}}); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "portable.json")
	if err := exportState(backup); err != nil {
		t.Fatal(err)
	}
	setStationImportConfig(t)
	for range 2 {
		if err := importState(backup, strings.NewReader("yes\n"), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	var reopened portableState
	if err := exportRecentCollections(&reopened); err != nil {
		t.Fatal(err)
	}
	if len(reopened.StationCollections) != 1 || len(reopened.MusicGroups) != 1 || len(reopened.SetRecaps) != 1 {
		t.Fatalf("recent collections lost or duplicated: %+v", reopened)
	}
}
