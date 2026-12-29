package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestMultiMarkCalibrationReviewAndEndpointChange(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	path, _ := appConfigPath(radioCalibrationFile)
	station, endpoint := "fixture", "https://fixture.example/primary"
	key := radioEndpointKey(station, endpoint)
	capture := radioCalibration{Station: station, Endpoint: key, Until: now.Add(time.Minute), Multi: true, Usable: true,
		Marks: []radioCalibrationMark{{now.Add(-3 * time.Second), 400}, {now.Add(-2 * time.Second), 600}, {now.Add(-time.Second), 500}}}
	if err := saveStateJSON(path, capture); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reviewCalibrationMarks(false, nil, &out, now); err != nil || !strings.Contains(out.String(), "median correction +500 ms · spread 200 ms") {
		t.Fatalf("%s %v", out.String(), err)
	}
	if err := reviewCalibrationMarks(true, strings.NewReader("yes\n"), &out, now); err != nil {
		t.Fatal(err)
	}
	offsetPath, _ := appConfigPath(radioEndpointOffsetsFile)
	offsets, err := readOptionalJSON[map[string]int64](offsetPath)
	if err != nil || offsets[key] != 500 {
		t.Fatalf("%v %v", offsets, err)
	}
	_ = (model{CurrentStationID: station, StationEndpoint: "https://fixture.example/backup"}).captureRadioCalibration(now)
	latest, err := readOptionalJSON[radioCalibration](path)
	if err != nil || !latest.Invalid || len(latest.Marks) != 0 {
		t.Fatalf("%+v %v", latest, err)
	}
}

func TestLyricTimingStatusDistinguishesLiveStaleAndDiscontinuity(t *testing.T) {
	now := time.Now()
	m := model{LastTrack: "track", Song: music.Song{Timeline: []music.Cue{{Text: "Synthetic cue"}}},
		RadioLyricsClock: radioLyricClock{track: "track", sample: now.Add(-10 * time.Second), anchored: true, playing: true}}
	if got := m.radioLyricTimingStatus(now); !strings.Contains(got, "fresh") {
		t.Fatal(got)
	}
	m.RadioLyricsClock.lostAnchor = true
	if got := m.radioLyricTimingStatus(now); !strings.Contains(got, "discontinuity") {
		t.Fatal(got)
	}
	m.RadioLyricsLiveVersion = true
	if got := m.radioLyricTimingStatus(now); !strings.Contains(got, "live version") {
		t.Fatal(got)
	}
}

func TestVerifiedPublisherRecordingRejectsConflictingVariant(t *testing.T) {
	const id = "26143e55-86dd-4ac0-bb4e-777d7aa33ede"
	play := publisherRadioPlay{RecordingID: id}
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture", Title: "Music", Duration: 90 * time.Second}
	candidate := metadata.EnrichmentCandidate{Artist: item.Artist, Title: item.Title, Duration: item.Duration, Identifiers: []metadata.Identifier{{Scheme: metadata.IdentifierMusicBrainz, Value: id}}}
	if _, status := reviewedPublisherRecording(item, play, candidate); status != metadata.MatchAccepted {
		t.Fatal(status)
	}
	candidate.Variant = "live in the studio"
	if _, status := reviewedPublisherRecording(item, play, candidate); status != metadata.MatchNone {
		t.Fatal(status)
	}
}

func TestImportedCalendarWeeklyCancellationAndDST(t *testing.T) {
	calendar := strings.ReplaceAll(`BEGIN:VCALENDAR
BEGIN:VEVENT
UID:sunday
DTSTART;TZID=America/New_York:20260301T200000
DTEND;TZID=America/New_York:20260301T210000
RRULE:FREQ=WEEKLY;COUNT=4
SUMMARY:Night show
END:VEVENT
BEGIN:VEVENT
UID:sunday
RECURRENCE-ID;TZID=America/New_York:20260308T200000
STATUS:CANCELLED
END:VEVENT
END:VCALENDAR`, "\n", "\r\n")
	now := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	schedule, err := importedCalendarSchedule(calendar, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(schedule.Programs) != 2 || !schedule.Programs[0].Cancelled || schedule.Programs[0].Start.UTC().Hour() != 0 || schedule.Programs[1].Cancelled {
		t.Fatalf("%+v", schedule.Programs)
	}
}

func TestFollowedScheduleChangesShowsMoveAndCancellation(t *testing.T) {
	now := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	airing := func(day, hour int, cancelled bool) radioProgram {
		at := now.Add(time.Duration(day*24+hour) * time.Hour)
		return radioProgram{ShowID: "fixture", Title: "Fixture show", Start: at, End: at.Add(time.Hour), Cancelled: cancelled}
	}
	before := stationSchedule{TimeZone: "UTC", Programs: []radioProgram{airing(1, 15, false), airing(2, 15, false)}}
	after := stationSchedule{TimeZone: "UTC", Programs: []radioProgram{airing(1, 16, false), airing(2, 15, true), airing(3, 15, false)}}
	got := compareFollowedAirings(followedRadioShow{ShowID: "fixture", Title: "Fixture show"}, before, after, now)
	var actions []string
	for _, change := range got {
		actions = append(actions, change.Action)
	}
	if !slices.Equal(actions, []string{"moved", "cancelled", "new airing"}) {
		t.Fatal(actions)
	}
}

func TestSelectiveQueueSnapshotKeepsRepeatedOccurrences(t *testing.T) {
	item := func(id string) source.MediaItem { return source.MediaItem{Title: id, Ref: source.ItemRef{ID: id}} }
	a, b, c, d := item("a"), item("b"), item("c"), item("d")
	current := []source.MediaItem{a, b, a, c}
	target := []source.MediaItem{d, a, c, a}
	changes := selectiveQueueChanges(current, target)
	all := make([]int, len(changes))
	for i := range all {
		all[i] = i + 1
	}
	if got := applySelectiveQueueChanges(current, changes, all); !reflect.DeepEqual(got, target) {
		t.Fatalf("got %v, want %v", got, target)
	}
	if got := applySelectiveQueueChanges(current, changes, []int{1}); !slices.Equal(got, []source.MediaItem{a, a, c}) {
		t.Fatal(got)
	}
}

func TestSelectiveQueueSnapshotPositionsNewItemsAroundUnchangedRows(t *testing.T) {
	item := func(id string) source.MediaItem { return source.MediaItem{Title: id, Ref: source.ItemRef{ID: id}} }
	a, b, c, d, e := item("a"), item("b"), item("c"), item("d"), item("e")
	current := []source.MediaItem{a, b, c, d}
	target := []source.MediaItem{c, b, e, a}
	changes := selectiveQueueChanges(current, target)
	all := make([]int, len(changes))
	for i := range all {
		all[i] = i + 1
	}
	if got := applySelectiveQueueChanges(current, changes, all); !slices.Equal(got, target) {
		t.Fatalf("got %v, want %v", got, target)
	}
}

func TestRecoveryReopensTypedPreferences(t *testing.T) {
	var out bytes.Buffer
	err := rehearseRecoverySnapshot(recoverySnapshot{Files: map[string][]byte{"media-queue.json": []byte("[]"), radioLyricOffsetsFile: []byte(`{"fixture":1}`)}}, &out)
	if err != nil || !strings.Contains(out.String(), "legacy format loaded") || !strings.Contains(out.String(), "reopened") {
		t.Fatalf("%v %s", err, out.String())
	}
	err = rehearseRecoverySnapshot(recoverySnapshot{Files: map[string][]byte{radioLyricOffsetsFile: []byte(`{"fixture":"invalid"}`)}}, &out)
	if err == nil {
		t.Fatal("syntactically valid but incompatible settings passed rehearsal")
	}
}

func TestInstrumentEditionHasDistinctCitedFacts(t *testing.T) {
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, entry := range (djNoteLibrary{Edition: 7}).filtered() {
		if entry.Note.Text == "" || entry.Note.Source == "" || !strings.HasPrefix(entry.Note.URL, "https://") || seen[entry.Note.Text] {
			t.Fatal(entry)
		}
		seen[entry.Note.Text] = true
		counts[entry.ID]++
	}
	if len(counts) != 3 {
		t.Fatal(counts)
	}
	for id, count := range counts {
		if count < 3 {
			t.Fatal(fmt.Sprint(id, " has ", count, " facts"))
		}
	}
}

func TestOfflineRepairReplacesBytesAndPreservesProtection(t *testing.T) {
	setStationImportConfig(t)
	publisher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = fmt.Fprint(w, "updated synthetic fixture")
	}))
	defer publisher.Close()
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Fixture episode", Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: publisher.URL}, ID: "episode", URI: publisher.URL + "/audio"}}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("previous fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path+".json", item); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".keep", nil, 0600); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSuffix(filepath.Base(path), ".audio")
	if err := repairOfflineEpisode(id, "redownload", strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile(path)
	if err != nil || string(audio) != "updated synthetic fixture" || !episodeProtected(item) {
		t.Fatalf("bytes=%q protected=%t err=%v", audio, episodeProtected(item), err)
	}
	if err := repairOfflineEpisode(id, "verify", nil, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestTranscriptPlanRejectsChangedBookmarkAfterReopening(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Fixture episode", Ref: source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: "https://example.test/feed"}, ID: "episode", URI: "https://example.test/episode"}}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("synthetic audio fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path+".json", item); err != nil {
		t.Fatal(err)
	}
	before := podcast.Transcript{Timed: true, Cues: []podcast.Cue{{Text: "Fixture", Start: time.Second}}}
	next := podcast.Transcript{Timed: true, Cues: []podcast.Cue{{Text: "Fixture", Start: time.Minute}}}
	if err := saveStateJSON(path+".publisher.json", offlineEpisodeMetadata{Transcript: before}); err != nil {
		t.Fatal(err)
	}
	marks, err := mediaBookmarksDir(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(filepath.Join(marks, "fixture.json"), mediaBookmark{Name: "Fixture", Position: time.Second, Item: item}); err != nil {
		t.Fatal(err)
	}
	plan := transcriptReviewPlan{Episode: mediaBookmarkItemKey(item), Before: before, Next: next, Changes: savedTranscriptCueChanges(item, before, next)}
	destination := filepath.Join(t.TempDir(), "plan.json")
	if err := saveStateJSON(destination, plan); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(filepath.Join(marks, "fixture.json"), mediaBookmark{Name: "Renamed", Position: time.Second, Item: item}); err != nil {
		t.Fatal(err)
	}
	if err := applyTranscriptReviewPlan(destination, strings.NewReader("yes\nyes\n"), io.Discard); !errors.Is(err, errStateChanged) {
		t.Fatalf("expected stale review, got %v", err)
	}
	if got := readOfflineEpisodeMetadata(item).Transcript; !reflect.DeepEqual(got, before) {
		t.Fatal(got)
	}
}
