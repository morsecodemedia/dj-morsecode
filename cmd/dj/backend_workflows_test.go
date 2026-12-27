package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestOfflineTranscriptExportKeepsVoiceAndRanges(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Artist: "Show", Title: "Fixture discussion", Duration: 7 * time.Second,
		Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: "https://example.org/feed"}, ID: "test", URI: "https://example.org/episode"}}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path+".json", item); err != nil {
		t.Fatal(err)
	}
	prior := offlineEpisodeMetadata{
		Transcript: podcast.Transcript{Timed: true, Cues: []podcast.Cue{{Start: time.Second, End: 2 * time.Second, Speaker: "Host", Text: "One < two & more."}}},
		Chapters:   []podcast.Chapter{{Title: "Chapter 1"}},
	}
	if err := saveStateJSON(path+".publisher.json", prior); err != nil {
		t.Fatal(err)
	}
	var list bytes.Buffer
	if err := listOfflineTranscripts(&list); err != nil || !strings.Contains(list.String(), mediaBookmarkItemKey(item)) {
		t.Fatalf("list: %s, %v", list.String(), err)
	}

	target := filepath.Join(t.TempDir(), "fixture.vtt")
	if err := exportOfflineTranscript(mediaBookmarkItemKey(item), target, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	expected := "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n<v Host>One &lt; two &amp; more.</v>\n\n"
	if err != nil || string(data) != expected {
		t.Fatalf("export: %s, %v", data, err)
	}
	if err := exportOfflineTranscript(item.Title, target, io.Discard); !os.IsExist(err) {
		t.Fatalf("export may overwrite an existing file: %v", err)
	}

	refreshed := podcast.Transcript{Timed: true, Cues: []podcast.Cue{{Start: time.Second, End: 3 * time.Second, Text: "Updated fixture."}}}
	if err := storeRefreshedTranscript(item, path, prior, refreshed, 1); err != nil {
		t.Fatal(err)
	}
	current := readOfflineEpisodeMetadata(item)
	if len(current.Chapters) != 1 || current.TranscriptVersion != 1 || current.Transcript.Cues[0].End != 3*time.Second {
		t.Fatalf("refresh did not retain the episode metadata: %+v", current)
	}
	if err := storeRefreshedTranscript(item, path, prior, prior.Transcript, 0); err == nil {
		t.Fatal("a stale refresh replaced a newer transcript")
	}
}

func TestPortableStatePreviewReportsDependenciesWithoutWriting(t *testing.T) {
	setStationImportConfig(t)
	set := savedDJSet{Name: "Broken set", VibeID: radio.Presets[0].ID, Length: setDurations[0], Stages: [3]int{2, 3, 4}}
	set.Custom[0] = djSetStage{Minutes: 10, MinEnergy: 2, MaxEnergy: 3, Queue: "Missing queue", QueueKind: "smart"}
	path := filepath.Join(t.TempDir(), "state.json")
	if err := saveStateJSON(path, portableState{Version: 1, DJSets: []savedDJSet{set}}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := importState(path, nil, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), `stage 1 · missing smart queue rule "Missing queue"`) || strings.Contains(output.String(), "Type yes") {
		t.Fatal(output.String())
	}
	dir, _ := djSetFolder()
	current, err := readSavedDJSets(dir)
	if err != nil || len(current) != 0 {
		t.Fatalf("preview wrote saved sets: %v, %v", current, err)
	}
}

func TestPortableQueuePreservesContiguousGroupsAndRekeysOnRestore(t *testing.T) {
	a, b, c, d := roadmapMedia("a"), roadmapMedia("b"), roadmapMedia("c"), roadmapMedia("d")
	a.QueueGroup, b.QueueGroup, d.QueueGroup = "workspace-only", "workspace-only", "workspace-only"
	pack := exportPortableQueue([]source.MediaItem{a, b, c, d})
	if len(pack) != 4 || pack[0].QueueGroup == a.QueueGroup || pack[0].QueueGroup != pack[1].QueueGroup ||
		pack[2].QueueGroup != "" || pack[3].QueueGroup == pack[0].QueueGroup {
		t.Fatalf("bad portable groups: %+v", pack)
	}
	result := restorePortableQueue(pack, func(item source.MediaItem) source.MediaItem { return item })
	if result[0].QueueGroup == "" || result[0].QueueGroup == pack[0].QueueGroup || result[0].QueueGroup != result[1].QueueGroup || result[3].QueueGroup == result[0].QueueGroup {
		t.Fatalf("bad restored groups: %+v", result)
	}
}

func TestRadioLyricClockRecoversFromOneFailedSampleAndReloadsOffsets(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	clock := radioLyricClock{root: 1, entry: 2, playing: true, anchored: true, sample: now, position: 40 * time.Second}
	clock.samplePlayback(playbackSnapshot{}, now.Add(time.Second))
	clock.samplePlayback(playbackSnapshot{Valid: true, RootID: 1, EntryID: 2, Position: 42 * time.Second}, now.Add(2*time.Second))
	if !clock.anchored || clock.elapsed != 2*time.Second {
		t.Fatalf("missed sample: %+v", clock)
	}
	path, _ := appConfigPath(radioLyricOffsetsFile)
	if err := saveStateJSON(path, map[string]int64{"fixture": 1500}); err != nil {
		t.Fatal(err)
	}
	clock.refreshCalibration("fixture", now)
	if clock.correction != 1500*time.Millisecond {
		t.Fatalf("initial offset: %+v", clock)
	}
	clock.publisherAnchor = true
	if err := saveStateJSON(path, map[string]int64{}); err != nil {
		t.Fatal(err)
	}
	clock.refreshCalibration("fixture", now.Add(4*time.Second))
	if clock.correction != 0 || clock.anchored || clock.publisherAnchor {
		t.Fatalf("publisher anchor survived reset: %+v", clock)
	}
}

func TestScheduleAuditFindsConflictsAndMissingTargets(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	result := auditScheduleRules([]djScheduleRule{
		{Days: []string{"Sun"}, At: "10:00", Set: "Daylight", AutoStart: true},
		{Days: []string{"Sunday"}, At: "10:00", Profile: "Morning", AutoStart: true},
		{Days: []string{"Sun"}, At: "11:00", Set: "Missing", AutoStart: true},
	}, []string{"Daylight"}, []string{"Morning"}, now)
	if len(result) != 3 || result[0].Next == nil || result[1].Next == nil || result[2].Next != nil ||
		len(result[0].Issues) != 1 || len(result[1].Issues) != 1 || len(result[2].Issues) != 1 {
		t.Fatalf("bad audit: %+v", result)
	}
}

func TestScheduledSlotIsClaimedOnlyOnce(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	type result struct {
		claimed bool
		err     error
	}
	const terminals = 6
	results := make(chan result, terminals)
	for range terminals {
		go func() { claimed, err := claimDJScheduleSlot(now); results <- result{claimed, err} }()
	}
	count := 0
	for range terminals {
		next := <-results
		if next.err != nil {
			t.Fatal(next.err)
		}
		if next.claimed {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d terminals claimed the same start", count)
	}
}

func TestOfflineAuditFindsResumableAndOrphanedFiles(t *testing.T) {
	t.Setenv("DJ_MORSECODE_OFFLINE_BUDGET_MIB", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "resume.audio.partial"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(filepath.Join(dir, "resume.audio.partial.json"), downloadResume{ETag: `"audio-version"`, URL: "https://example.org/episode"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "orphan.audio"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	report, err := scanOfflineDownloads(dir)
	if err != nil || len(report.Episodes) != 2 || !report.Episodes[1].Resumable ||
		report.Episodes[0].Complete || len(report.Episodes[0].Issues) != 1 || report.UsedBytes != 11 {
		t.Fatalf("unexpected audit: %+v %v", report, err)
	}
}

func TestListeningTimeCommandFiltersAndProtectsExport(t *testing.T) {
	setStationImportConfig(t)
	sink := observation.OpenUserListeningSink()
	now := time.Now().UTC()
	sink.SessionID = "id1"
	sink.RecordListeningTime(observation.ListeningTime{Day: now, StationID: "station-one", Audible: time.Minute})
	sink.SessionID = "id2"
	sink.RecordListeningTime(observation.ListeningTime{Day: now, StationID: "station-two", Audible: time.Second})
	if err := sink.FlushListeningTime(); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "report.csv")
	if err := exportListeningTime(output, "station:station-one session:id1", io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil || !strings.Contains(string(data), "station-one") || strings.Contains(string(data), "station-two") {
		t.Fatalf("filtered CSV: %s %v", data, err)
	}
	if safeCSVReportField("=1+1") != "'=1+1" || safeCSVReportField("station-one") != "station-one" {
		t.Fatal("unexpected CSV escaping")
	}
}
