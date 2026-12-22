package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestQueueKeepsUnavailableLocalItemAcrossRestart(t *testing.T) {
	setStationImportConfig(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path, state, err := openQueueState()
	if err != nil {
		t.Fatal(err)
	}
	item := source.MediaItem{Kind: source.MediaTrack, Ref: source.ItemRef{Source: source.Source{Kind: source.KindLocal, URI: dir}, ID: "missing.wav", Name: "Missing"}}
	if err := saveStateJSON(path, []source.MediaItem{item}); err != nil {
		t.Fatal(err)
	}
	_, state, err = openQueueState()
	if err != nil || len(state.Upcoming) != 1 {
		t.Fatalf("legacy queue: %+v %v", state, err)
	}
	m := model{MediaQueuePath: path, MediaQueue: state.Upcoming, MusicDirectory: dir}
	m = m.playNextQueuedMedia()
	_, state, err = openQueueState()
	if err != nil || len(state.Upcoming) != 0 || len(state.Skipped) != 1 || state.Skipped[0].Reason == "" {
		t.Fatalf("skipped queue after reload: %+v %v", state, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "missing.wav"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	m = model{MediaQueuePath: path, SkippedMedia: state.Skipped, MusicDirectory: dir}
	m = m.updateSkippedQueue("r")
	_, state, err = openQueueState()
	if err != nil || len(state.Upcoming) != 1 || len(state.Skipped) != 0 || m.PendingEntryID != 0 {
		t.Fatalf("retry did not restore upcoming media without playing: %+v %v", state, err)
	}
}

func TestEndpointOutcomesPersistWithoutChangingTuneOutcomes(t *testing.T) {
	setStationImportConfig(t)
	m := model{ObservationHistory: observation.OpenUserListeningSink()}
	m = m.recordEndpoint("fixture", "https://example.test/a", "startup timeout")
	m = m.recordEndpoint("fixture", "https://example.test/b", "playing")
	m = m.recordEndpoint("fixture", "https://example.test/b", "startup requested")
	sink := observation.OpenUserListeningSink()
	events := sink.EndpointOutcomes("fixture")
	if len(events) != 2 || events["https://example.test/a"].Status != "startup timeout" ||
		events["https://example.test/b"].Status != "playing" || len(sink.StationOutcomes()) != 0 {
		t.Fatalf("restored endpoint outcomes: %+v", events)
	}
}

func TestMediaPositionRequiresMatchingEntryAndSurvivesRestart(t *testing.T) {
	setStationImportConfig(t)
	path, positions, err := openMediaProgress()
	if err != nil {
		t.Fatal(err)
	}
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{ID: "episode", Source: source.Source{Kind: source.KindPodcast, URI: "https://example.test/feed"}}}
	m := model{MediaProgressPath: path, MediaPositions: positions, SourceMedia: item, PlayingEntryID: 5}
	snapshot := playbackSnapshot{Valid: true, RootID: 6, Duration: 10 * time.Minute, Position: 45 * time.Second}
	m = m.checkpointMedia(snapshot, time.Now(), true)
	if m.mediaPosition(item) != 0 {
		t.Fatal("progress from a different playback entry was accepted")
	}
	snapshot.RootID = 5
	m = m.checkpointMedia(snapshot, time.Now(), true)
	_, positions, err = openMediaProgress()
	if err != nil || positions[progressKey(item)] != 45*time.Second {
		t.Fatalf("restored progress: %+v %v", positions, err)
	}
}

func TestPromotingBackupPreservesStationIdentityAndOrder(t *testing.T) {
	setStationImportConfig(t)
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	station := radio.Station{ID: "fixture-backup-promotion", Name: "Fixture", StreamURL: "https://example.test/primary",
		BackupURLs: []string{"https://example.test/backup", "https://example.test/other"}, Genre: "Ambient"}
	if err := catalog.Add([]radio.Station{station}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.PromoteStationBackup(station.ID, station.BackupURLs[0]); err != nil {
		t.Fatal(err)
	}
	catalog, err = radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, updated := range catalog.Stations() {
		if updated.ID != station.ID {
			continue
		}
		if updated.StreamURL != station.BackupURLs[0] || !slices.Equal(updated.BackupURLs, []string{station.StreamURL, station.BackupURLs[1]}) || updated.Genre != station.Genre {
			t.Fatalf("updated station: %+v", updated)
		}
		return
	}
	t.Fatal("station ID was lost")
}

func TestICYTitleSamplingDeduplicatesPublisherValues(t *testing.T) {
	var stream bytes.Buffer
	for _, title := range []string{"Artist - First", "Artist - First", "Artist - Second"} {
		media := "StreamTitle='" + title + "';"
		size := (len(media) + 15) / 16
		stream.WriteString("audio")
		stream.WriteByte(byte(size))
		stream.WriteString(media)
		stream.Write(make([]byte, size*16-len(media)))
	}
	if titles := readICYTitles(&stream, 5); !slices.Equal(titles, []string{"Artist - First", "Artist - Second"}) {
		t.Fatalf("sampled titles: %v", titles)
	}
}
