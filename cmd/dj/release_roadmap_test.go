package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func roadmapMedia(id string) source.MediaItem {
	return source.MediaItem{Kind: source.MediaTrack, Artist: "The Artist", Title: "A Track", Album: "The Album",
		Ref: source.ItemRef{Source: source.Source{Kind: source.KindLocal}, ID: id}}
}

func TestQueueAndProgressKeepOtherInstanceChanges(t *testing.T) {
	setStationImportConfig(t)
	queuePath, _, err := openQueueState()
	if err != nil {
		t.Fatal(err)
	}
	progressPath, _, err := openMediaProgress()
	if err != nil {
		t.Fatal(err)
	}
	first, second := roadmapMedia("first.wav"), roadmapMedia("second.wav")
	a := model{MediaQueuePath: queuePath, MediaProgressPath: progressPath}
	b := a
	if !a.replaceMediaQueue([]source.MediaItem{first}) || b.replaceMediaQueue([]source.MediaItem{second}) || !slices.Equal(b.MediaQueue, []source.MediaItem{first}) {
		t.Fatalf("stale queue write should be rejected and refreshed: %+v", b.MediaQueue)
	}
	if !b.replaceMediaQueue(append(slices.Clone(b.MediaQueue), second)) ||
		!a.recordFailedQueuePlayback(first, "fixture failed") || len(a.MediaQueue) != 2 || len(a.SkippedMedia) != 1 {
		t.Fatalf("player failure overwrote another instance's edit: %v", a.PlaybackStatus)
	}
	a = a.storeMediaPosition(first, 20*time.Second)
	b = b.storeMediaPosition(second, 25*time.Second)
	a = a.storeMediaPosition(first, 30*time.Second)
	b = b.storeMediaPosition(first, 40*time.Second).storeMediaPosition(first, 50*time.Second)
	_, positions, err := openMediaProgress()
	if err != nil || positions[progressKey(first)] != 30*time.Second || positions[progressKey(second)] != 25*time.Second {
		t.Fatalf("stale progress overwrite or lost unrelated item: %v / %v", positions, err)
	}
	path, err := audioLevelingPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveReviewedPreference(path, loadAudioLeveling, audioLeveling{}, audioLeveling{1}); err != nil {
		t.Fatal(err)
	}
	if err := saveReviewedPreference(path, loadAudioLeveling, audioLeveling{}, audioLeveling{0, 2}); err == nil {
		t.Fatal("stale preference write succeeded")
	}
}

func TestListeningTimeRestartsAndHonorsPrivacy(t *testing.T) {
	setStationImportConfig(t)
	now := time.Date(2026, 12, 23, 13, 0, 0, 0, time.Local)
	sink := observation.OpenUserListeningSink()
	m := model{ObservationHistory: sink, PlayingEntryID: 15, CurrentStationID: "z100"}
	active := playbackSnapshot{Valid: true, Audible: true, RootID: 15}
	m.measureListeningTime(active, now)
	m.measureListeningTime(active, now.Add(time.Second))
	paused := playbackSnapshot{Valid: true, Paused: true, RootID: 15}
	m.measureListeningTime(paused, now.Add(2*time.Second))
	m.measureListeningTime(paused, now.Add(3*time.Second))
	buffering := playbackSnapshot{Valid: true, IsIdle: true, RootID: 15}
	m.measureListeningTime(buffering, now.Add(4*time.Second))
	m.measureListeningTime(buffering, now.Add(5*time.Second))
	m.measureListeningTime(buffering, now.Add(10*time.Second))
	sink.Paused = true
	m.measureListeningTime(active, now.Add(11*time.Second))
	m.measureListeningTime(active, now.Add(12*time.Second))
	if err := sink.FlushListeningTime(); err != nil {
		t.Fatal(err)
	}
	reopened := observation.OpenUserListeningSink()
	entries := reopened.ListeningTimes()
	if len(entries) != 1 || entries[0].Audible != time.Second || entries[0].Paused != time.Second || entries[0].Buffering != time.Second {
		t.Fatalf("incorrect listening time after restart: %+v", entries)
	}
	start := time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)
	plan, err := reopened.PreviewDeletion(observation.HistoryRange{From: start, Until: start.AddDate(0, 0, 1), Stations: true})
	if err != nil || plan.Count != 1 {
		t.Fatalf("history privacy preview missed listening time: %+v / %v", plan, err)
	}
	if err := reopened.ApplyDeletion(plan); err != nil {
		t.Fatal(err)
	}
	if entries := observation.OpenUserListeningSink().ListeningTimes(); len(entries) != 0 {
		t.Fatalf("deleted listening time returned: %+v", entries)
	}
}

func TestRestorePreviewMapsLibraryAndRechecksOnConfirm(t *testing.T) {
	setStationImportConfig(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "track.wav"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	roots, _ := json.Marshal(map[string]string{"this-machine": root})
	t.Setenv("DJ_MORSECODE_MUSIC_ROOTS", string(roots))
	track := roadmapMedia("track.wav")
	track.Ref.Source.ID = "old-machine"
	config := t.TempDir()
	mapping, state := filepath.Join(config, "mapping.json"), filepath.Join(config, "state.json")
	if err := os.WriteFile(mapping, []byte(`{"old-machine":"this-machine"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(state, portableState{Version: 1, Upcoming: []source.MediaItem{track}}); err != nil {
		t.Fatal(err)
	}
	var preview bytes.Buffer
	err := importState(state, restoreConfirmReader{confirm: func() {
		if err := os.Remove(filepath.Join(root, "track.wav")); err != nil {
			t.Fatal(err)
		}
	}}, &preview, mapping)
	if err == nil || !strings.Contains(preview.String(), "Local files · 1/1") {
		t.Fatalf("restore should detect a change after preview: %q / %v", preview.String(), err)
	}
	if _, current, err := openQueueState(); err != nil || len(current.Upcoming) != 0 {
		t.Fatalf("restore wrote after failed recheck: %+v / %v", current, err)
	}
	if err := os.WriteFile(filepath.Join(root, "track.wav"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := importState(state, strings.NewReader("yes\n"), &preview, mapping); err != nil {
		t.Fatal(err)
	}
	_, current, err := openQueueState()
	if err != nil || len(current.Upcoming) != 1 || current.Upcoming[0].Ref.Source.ID != "this-machine" {
		t.Fatalf("mapped restore was not committed: %+v / %v", current, err)
	}
}

type restoreConfirmReader struct{ confirm func() }

func (r restoreConfirmReader) Read(p []byte) (int, error) {
	r.confirm()
	return copy(p, "yes\n"), nil
}

func TestKEXPScheduleRejectsWrongWeekdayAndKeepsOvernightTime(t *testing.T) {
	loc, err := time.LoadLocation(kexpTimeZone)
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 12, 21, 0, 0, 0, 0, loc)
	data := []byte(`<h2 id="weekday-header">Monday</h2>
	<div class="ScheduleListItem"><div class="ScheduleListItem-time">10PM-1AM</div>
	<h3 class="ScheduleListItem-title"><a href="https://www.kexp.org/shows/fixture/">Evening</a></h3>
	<span class="ScheduleListItem-host">Fixture Host</span></div>
	<div class="ScheduleListItem"><div class="ScheduleListItem-time">1AM-5AM</div>
	<h3 class="ScheduleListItem-title">Overnight</h3></div>`)
	rows, err := parseKEXPSchedule(data, monday)
	if err != nil || len(rows) != 2 || rows[0].ShowID != "/shows/fixture" || !rows[0].End.Equal(rows[1].Start) || rows[1].Start.Day() != 22 {
		t.Fatalf("overnight schedule: %+v / %v", rows, err)
	}
	if rows[0].Presenter != "Fixture Host" {
		t.Fatalf("publisher host was not mapped: %+v", rows[0])
	}
	if _, err := parseKEXPSchedule(data, monday.AddDate(0, 0, 1)); err == nil {
		t.Fatal("accepted wrong-day schedule")
	}
}

func TestKEXPPublisherSchedule(t *testing.T) {
	if os.Getenv("DJ_TEST_KEXP_SCHEDULE") != "1" {
		t.Skip("set DJ_TEST_KEXP_SCHEDULE=1 to check the live publisher schedule")
	}
	schedule, err := readKEXPSchedule(t.Context(), time.Now(), true)
	if err != nil || len(schedule.Programs) < 2 || schedule.TimeZone != kexpTimeZone {
		t.Fatalf("publisher schedule unavailable or unparsable: %d programs, %v", len(schedule.Programs), err)
	}
}

func TestDownloadedPublisherMetadataOpensOffline(t *testing.T) {
	setStationImportConfig(t)
	publisher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/audio":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(smokeWAV())
		case "/captions":
			w.Header().Set("Content-Type", "text/vtt")
			_, _ = w.Write([]byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nAn offline caption\n"))
		case "/chapters":
			_, _ = w.Write([]byte(`{"chapters":[{"startTime":0,"title":"Opening"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(publisher.Close)
	item := source.MediaItem{Kind: source.MediaEpisode,
		Ref:           source.ItemRef{Source: source.Source{Kind: source.KindPodcast, URI: publisher.URL}, ID: "fixture", URI: publisher.URL + "/audio"},
		TranscriptURL: publisher.URL + "/captions", TranscriptType: "text/vtt", ChaptersURL: publisher.URL + "/chapters"}
	if err := savePodcastDownload(t.Context(), item); err != nil {
		t.Fatal(err)
	}
	publisher.Close()
	m := model{SourceMedia: item}
	transcript, fetch := m.openTranscript()
	if fetch != nil || len(transcript.(model).Transcript.Data.Cues) != 1 {
		t.Fatal("downloaded transcript did not open offline")
	}
	chapters, fetch := m.openChapters()
	if fetch != nil || len(chapters.(model).Chapters.Chapters) != 1 {
		t.Fatal("downloaded chapters did not open offline")
	}
}

func TestCatalogThreeWayMergeKeepsLocalConflict(t *testing.T) {
	baseline := radio.Station{ID: "station", Name: "Original", StreamURL: "https://example.org/original", Homepage: "https://example.org/"}
	local, next := baseline, baseline
	local.Name = "Local name"
	next.Name = "Incoming name"
	next.StreamURL = "https://example.org/new"
	got, conflicts, err := mergeCatalogStation(local, baseline, next, true)
	if err != nil || got.Name != local.Name || got.StreamURL != next.StreamURL || !slices.Equal(conflicts, []string{"name"}) {
		t.Fatalf("three-way merge: %+v / %v / %v", got, conflicts, err)
	}
}

func TestRotationPicksUpTrackIdentityAfterDeadlineStarts(t *testing.T) {
	now := time.Now()
	m := model{ActiveIntent: radio.VibeIntent(radio.Presets[0]), LastStationConfirmedAt: now.Add(-stationRotationInterval)}
	snapshot := playbackSnapshot{IsRadio: true}
	m, _ = m.scheduledStationRotation(now, snapshot, metadata.PlaybackItem{}, false)
	track := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Artist", Title: "First"}
	m.PlaybackItem = track
	m, _ = m.scheduledStationRotation(now.Add(time.Second), snapshot, metadata.PlaybackItem{}, true)
	if !m.StationRotation.Track.SameTrackIdentity(track) || !m.StationRotation.RetryAt.IsZero() {
		t.Fatalf("rotation did not hold the identified track: %+v", m.StationRotation)
	}
	m.PlaybackItem.Title = "Next"
	m, _ = m.scheduledStationRotation(now.Add(2*time.Second), snapshot, track, true)
	if m.StationRotation.RetryAt.IsZero() {
		t.Fatalf("rotation did not attempt tune at the boundary: %+v", m.StationRotation)
	}
}
