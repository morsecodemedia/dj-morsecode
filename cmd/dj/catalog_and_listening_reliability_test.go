package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestCatalogConflictReviewAppliesOnlySelectedFields(t *testing.T) {
	setStationImportConfig(t)
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	station := radio.Station{ID: "conflict-review-fixture", Name: "Original", Genre: "Rock", StreamURL: "https://example.test/live"}
	if err := catalog.Add([]radio.Station{station}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "sources.json")
	if err := saveStateJSON(path, []catalogConflictSource{
		{Source: "Directory", ObservedOn: "2026-12-31", Name: "Directory name", Genre: "Jazz"},
		{Source: "Publisher", ObservedOn: "2026-12-31", Name: "Publisher name", Genre: "Rock"},
	}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reviewCatalogConflicts([]string{station.ID, path}, strings.NewReader("2\n\nyes\n"), &out); err != nil {
		t.Fatal(err)
	}
	catalog, err = radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, saved := range catalog.Stations() {
		if saved.ID != station.ID {
			continue
		}
		evidence := saved.ClassificationEvidence["name"]
		if saved.Name != "Publisher name" || saved.Genre != "Rock" || len(evidence) != 1 || evidence[0].ObservedOn != "2026-12-31" {
			t.Fatalf("incorrect reviewed station: %+v", saved)
		}
		return
	}
	t.Fatal("station disappeared")
}

func TestPublisherTranscriptSearchDoesNotFetchEpisodeAudio(t *testing.T) {
	setStationImportConfig(t)
	var audioRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/transcript.vtt" {
			w.Header().Set("Content-Type", "text/vtt")
			fmt.Fprint(w, "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nBlue circuit fixture\n")
			return
		}
		audioRequests.Add(1)
		http.NotFound(w, r)
	}))
	defer server.Close()
	feed := server.URL + "/feed"
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Fixture episode",
		Ref:           source.ItemRef{ID: "fixture", URI: server.URL + "/episode.wav", Source: source.Source{Kind: source.KindPodcast, URI: feed}},
		TranscriptURL: server.URL + "/transcript.vtt", TranscriptType: "text/vtt", Duration: time.Minute}
	path, _, err := openEpisodeCache()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, map[string]podcast.Feed{feed: {Episodes: []source.MediaItem{item}}}); err != nil {
		t.Fatal(err)
	}
	if err := cachePublisherTranscripts(t.Context(), []string{feed, "fixture"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := searchOfflineTranscripts([]string{"Blue circuit"}, &out); err != nil || !strings.Contains(out.String(), "Fixture episode") || audioRequests.Load() != 0 {
		t.Fatalf("search=%q audio requests=%d err=%v", &out, audioRequests.Load(), err)
	}
	entry := cachedTranscript(item)
	item.Ref.URI = server.URL + "/replaced.wav"
	if transcript, reason := reviewedTranscript(item, entry.Data, entry.Enclosure); transcript.Timed || reason == "" {
		t.Fatalf("changed audio edition retained timed cues: %q", reason)
	}
}

func TestOfflineShowLimitChecksInstalledAudio(t *testing.T) {
	setStationImportConfig(t)
	feed := "https://example.test/feed"
	makeItem := func(id string) source.MediaItem {
		return source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{ID: id, URI: "https://example.test/" + id, Source: source.Source{Kind: source.KindPodcast, URI: feed}}}
	}
	first, second := makeItem("one"), makeItem("two")
	path, err := appConfigPath(offlineShowPolicyFile)
	if err != nil {
		t.Fatal(err)
	}
	const half = 600000
	if err := saveStateJSON(path, map[string]int64{feed: 1000000}); err != nil {
		t.Fatal(err)
	}
	for i, item := range []source.MediaItem{first, second} {
		destination, err := podcastDownloadPath(item)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			t.Fatal(err)
		}
		staged := filepath.Join(t.TempDir(), "audio")
		if err := os.WriteFile(staged, make([]byte, half), 0600); err != nil {
			t.Fatal(err)
		}
		err = installEpisodeDownload(staged, destination, half, item)
		if i == 0 && err != nil || i == 1 && (err == nil || !strings.Contains(err.Error(), "limit for this show")) {
			t.Fatalf("install %d: %v", i, err)
		}
	}
}

func TestRecoveryCheckpointRequiresMatchingRecordingAndDuration(t *testing.T) {
	a := source.MediaItem{Kind: source.MediaTrack, RecordingID: "recording", Duration: time.Minute}
	b := a
	b.Duration += time.Second
	if !compatibleMediaCheckpoint(a, b) {
		t.Fatal("matching recording denied")
	}
	b.Duration += 4 * time.Second
	if compatibleMediaCheckpoint(a, b) {
		t.Fatal("incompatible duration allowed")
	}
	b = a
	b.RecordingID = "another version"
	if compatibleMediaCheckpoint(a, b) {
		t.Fatal("conflicting recording allowed")
	}
	if classifyMediaFailure("HTTP 403 forbidden") != failureAuthorization ||
		classifyMediaFailure("connection reset") != failureTransport ||
		classifyMediaFailure("No such file") != failureMissing {
		t.Fatal("failure classes not distinguished")
	}
}

func TestShareableIncidentExportSuppressesIdentifiersAndAbsoluteTime(t *testing.T) {
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	events := []playbackIncident{
		{At: now, Phase: incidentPhase("fixture-phase-token")},
		{At: now, Phase: incidentMediaRequest, Source: source.Kind("fixture-source-token"), QueueDepth: 3},
		{At: now.Add(time.Second), Phase: incidentTransport, Source: source.KindPodcast},
	}
	var out bytes.Buffer
	if err := writeShareableIncidents(&out, events); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "fixture-") || strings.Contains(out.String(), "2027-01") ||
		!strings.Contains(out.String(), `"offset_ms":1000`) || !strings.Contains(out.String(), `"source":"podcast"`) {
		t.Fatalf("invalid public incident export: %s", &out)
	}
}

func TestQueueRevisionSelectionRestoresWholeChangedGroup(t *testing.T) {
	changes := []queueSnapshotChange{{item: source.MediaItem{QueueGroup: "album-a"}},
		{item: source.MediaItem{QueueGroup: "album-b"}}, {item: source.MediaItem{QueueGroup: "album-a"}}}
	selected, err := queueRevisionSelection("group:album-a", changes)
	if err != nil || len(selected) != 2 || selected[0] != 1 || selected[1] != 3 {
		t.Fatalf("unexpected grouped selection %v: %v", selected, err)
	}
}
