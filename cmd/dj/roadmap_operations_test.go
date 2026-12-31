package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestRadioMetadataTemporaryRewind(t *testing.T) {
	now := time.Now()
	sample := func(entry int64, title string) playbackSnapshot {
		return playbackSnapshot{Valid: true, IsRadio: true, RootID: 1, EntryID: entry,
			Metadata: map[string]string{"icy-title": "Fixture Artist - " + title}}
	}
	m, _ := (model{}).guardRadioMetadata(sample(1, "First"), now)
	m, _ = m.guardRadioMetadata(sample(1, "Second"), now.Add(time.Second))
	m, replay := m.guardRadioMetadata(sample(1, "First"), now.Add(2*time.Second))
	if len(replay.Metadata) != 0 {
		t.Fatal("transient previous title was accepted")
	}
	_, replay = m.guardRadioMetadata(sample(1, "First"), now.Add(3*time.Second))
	if len(replay.Metadata) == 0 {
		t.Fatal("sustained repeat was suppressed")
	}
	_, replay = m.guardRadioMetadata(sample(2, "First"), now.Add(2*time.Second))
	if len(replay.Metadata) == 0 {
		t.Fatal("new endpoint inherited the old metadata guard")
	}
}

func TestAzuraPublisherRequiresFreshMatchingPlay(t *testing.T) {
	now := time.Unix(1800000000, 0)
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Fixture", Title: "Song"}
	for _, f := range []struct {
		name, shortcode string
		elapsed         time.Duration
		want            bool
	}{
		{"matching", "fixture", 3 * time.Second, true},
		{"stale", "fixture", 110 * time.Second, false},
		{"other station", "wrong", 3 * time.Second, false},
	} {
		t.Run(f.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"station":{"id":1,"shortcode":%q},"is_online":true,"now_playing":{"played_at":%d,"duration":90,"song":{"artist":"Fixture","title":"Song","album":"Studio"}}}`, f.shortcode, now.Add(-f.elapsed).Unix())
			}))
			defer server.Close()
			play, ok := readAzuraPublisherPlay(t.Context(), server.Client(), server.URL+"/api/nowplaying/fixture", item, now)
			if ok != f.want || ok && play.Album != "Studio" {
				t.Fatalf("ok=%t play=%+v", ok, play)
			}
		})
	}
}

func TestWFMUWeeklyScheduleOvernightAndSpringForward(t *testing.T) {
	var page strings.Builder
	program := func(clock, id, title string) {
		fmt.Fprintf(&page, `<div class="program"><span class="programtime"><a name="%s">%s</a></span><span class="programtitle">%s</span><span class="programdj">Fixture Host</span><div class="programdescription">Fixture Description</div></div>`, id, clock, title)
	}
	for _, day := range []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"} {
		fmt.Fprintf(&page, `<section class="fullday"><div class="dayname">%s</div>`, day)
		program("6 AM - 7 AM", "DAY", "Day show")
		if day == "Saturday" {
			program("11 PM - Midnight", "SAT", "Late show")
			program("Midnight - 1 AM", "MN", "Overnight Cancelled")
			program("2 AM - 3 AM", "DST", "Skipped clock hour")
		}
		page.WriteString("</section>")
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 7, 22, 0, 0, 0, loc)
	result, err := parseWFMUSchedule([]byte(page.String()), now, 2)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, show := range result.Programs {
		switch show.ShowID {
		case "MN":
			found = show.Cancelled && show.Start.Day() == 8 && show.Start.Hour() == 0 &&
				show.Presenter == "Fixture Host" && show.Description == "Fixture Description"
		case "DST":
			t.Fatal("nonexistent local clock time was scheduled")
		}
	}
	if !found {
		t.Fatalf("missing cancelled overnight item: %+v", result.Programs)
	}
}

func TestLyricCoverageStoresOnlyDailyStationCounts(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	if err := recordLyricCoverage("fixture", lrclibSongMsg{RadioResponse: true, Content: "do not store this cue", TrackID: "private title"}, now); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeLyricCoverage("fixture", &out, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 timed") || strings.Contains(out.String(), "private title") {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := writeLyricCoverage("fixture", &out, now.AddDate(0, 0, 30)); err != nil || !strings.Contains(out.String(), "No recorded") {
		t.Fatalf("%v %s", err, out.String())
	}
}

func TestCatalogEvidencePlanRejectsStaleBaseline(t *testing.T) {
	setStationImportConfig(t)
	c, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := c.Stations()
	prior := stations[0]
	next := prior
	next.Genre = "fixture revised"
	path := t.TempDir() + "/evidence.json"
	if err := writeCatalogEvidencePlan(path, stations, []radio.StationEdit{{Before: prior, After: next}}); err != nil {
		t.Fatal(err)
	}
	edit := prior
	edit.Name += " Fixture"
	if err := c.EditStation(prior, edit); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := applyCatalogEvidencePlan(path, strings.NewReader("yes\n"), &out); err == nil {
		t.Fatal("stale catalog plan accepted")
	}
}

func TestOfflinePublisherRetryClassification(t *testing.T) {
	now := time.Unix(1800000000, 0)
	job := offlineJob{RunAfter: now}
	deferOfflineRetry(&job, offlinePublisherError{status: 429, retryAfter: "900"}, now)
	if job.Attempts != 1 || !job.RunAfter.Equal(now.Add(15*time.Minute)) || job.Review != "" {
		t.Fatal(job)
	}
	deferOfflineRetry(&job, offlinePublisherError{status: 410}, now)
	if job.Review == "" || offlineJobDue(job, now.AddDate(0, 0, 1)) {
		t.Fatal(job)
	}
}

func TestMixedTranscriptExportAndPhrase(t *testing.T) {
	tr := podcast.Transcript{Timed: true, Cues: []podcast.Cue{
		{Start: time.Second, Text: "Timed opening"},
		{Untimed: true, Text: "An untimed paragraph", Speaker: "Guest Person"},
		{Start: 5 * time.Second, Text: "Timed close"},
	}}
	var out bytes.Buffer
	skipped, err := writeTranscriptExport(&out, ".vtt", tr, 10*time.Second)
	if err != nil || skipped != 1 || !strings.Contains(out.String(), "00:00:01.000 --> 00:00:05.000") || strings.Contains(out.String(), "paragraph") {
		t.Fatalf("%d %v %s", skipped, err, out.String())
	}
	item := source.MediaItem{Artist: "Fixture Show"}
	if !matchesOfflineTranscriptTerms([]string{"show:Fixture Show", "speaker:Guest Person", "untimed", "paragraph"}, item, tr.Cues[1]) ||
		matchesOfflineTranscriptTerms([]string{"paragraph untimed"}, item, tr.Cues[1]) {
		t.Fatal("phrase or field matching failed")
	}
}

func TestIsolatedRecoveryRehearsal(t *testing.T) {
	var out bytes.Buffer
	err := rehearseRecoverySnapshot(recoverySnapshot{Files: map[string][]byte{"media-queue.json": []byte("[]")}}, &out)
	if err != nil || !strings.Contains(out.String(), "verified 1 files") {
		t.Fatalf("%v %s", err, out.String())
	}
	if err := rehearseRecoverySnapshot(recoverySnapshot{Files: map[string][]byte{"../setup.json": []byte("{}")}}, &out); err == nil {
		t.Fatal("invalid recovery path accepted")
	}
}

func TestArrangementDJNoteEdition(t *testing.T) {
	edition := (djNoteLibrary{Edition: 6}).filtered()
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, entry := range edition {
		if seen[entry.Note.Text] || entry.Note.Text == "" || !strings.HasPrefix(entry.Note.URL, "https://") {
			t.Fatalf("missing or duplicate fact: %+v", entry)
		}
		seen[entry.Note.Text] = true
		counts[entry.ID]++
	}
	if len(counts) != 3 {
		t.Fatal(counts)
	}
	for id, n := range counts {
		if n < 3 {
			t.Fatalf("%s has %d facts", id, n)
		}
	}
}
