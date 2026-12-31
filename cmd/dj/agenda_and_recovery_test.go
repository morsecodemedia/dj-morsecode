package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestImportedAiringKeepsIdentityWhenRecurrenceMoves(t *testing.T) {
	base := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:fixture\nSUMMARY:Morning\nDESCRIPTION:Jazz interviews\nDTSTART:20270104T150000Z\nDTEND:20270104T160000Z\nRRULE:FREQ=WEEKLY\nEND:VEVENT\n"
	moved := "BEGIN:VEVENT\nUID:fixture\nRECURRENCE-ID:20270104T150000Z\nSUMMARY:Morning\nDTSTART:20270104T170000Z\nDTEND:20270104T180000Z\nEND:VEVENT\n"
	lo := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	a, err := importedCalendarScheduleRange(base+"END:VCALENDAR\n", lo, lo.AddDate(0, 0, 8))
	if err != nil {
		t.Fatal(err)
	}
	b, err := importedCalendarScheduleRange(base+moved+"END:VCALENDAR\n", lo, lo.AddDate(0, 0, 8))
	if err != nil {
		t.Fatal(err)
	}
	show := followedRadioShow{StationID: "fixture", ShowID: "fixture"}
	if len(a.Programs) != 2 || len(b.Programs) != 2 || icalUID(show, a.Programs[0]) != icalUID(show, b.Programs[0]) ||
		icalUID(show, b.Programs[0]) == icalUID(show, b.Programs[1]) || b.Programs[0].Start.Hour() != 17 {
		t.Fatalf("misidentified moved recurrence: %+v", b.Programs)
	}
	publisher := stationSchedule{TimeZone: "UTC", Programs: []radioProgram{{Title: "Morning", ShowID: "fixture", Start: a.Programs[0].Start}}}
	fresh := stationSchedule{TimeZone: "UTC", Programs: []radioProgram{{Title: "Morning", ShowID: "fixture", Start: b.Programs[0].Start}}}
	fresh = preservePublisherAiringOrigins(publisher, fresh)
	if icalUID(show, publisher.Programs[0]) != icalUID(show, fresh.Programs[0]) {
		t.Fatal("publisher refresh dropped an unambiguous airing identity")
	}
}

func TestAgendaSeriesAlertAndOverride(t *testing.T) {
	setStationImportConfig(t)
	now := time.Date(2027, 1, 4, 15, 0, 0, 0, time.UTC)
	const id = "1plPyJdXKIY"
	args := []string{"save", "https://youtu.be/" + id, now.Add(15 * time.Minute).Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339), "Late Jazz", "DJ Example"}
	if err := manageAgendaYouTube(args, strings.NewReader(""), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := agendaAlerts([]string{"set", id, "30"}, io.Discard, now); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := agendaAlerts(nil, &out, now); err != nil || !strings.Contains(out.String(), "starts at") {
		t.Fatalf("missing reminder: %s %v", &out, err)
	}
	out.Reset()
	if err := agendaAlerts(nil, &out, now); err != nil || out.Len() != 0 {
		t.Fatalf("duplicate reminder: %s %v", &out, err)
	}
	if err := reviewAgendaOverride([]string{"cancel", id}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := agendaAlerts(nil, &out, now); err != nil || !strings.Contains(out.String(), "canceled") {
		t.Fatalf("missing cancellation: %s %v", &out, err)
	}
	rows, _, err := collectShowAgenda([]string{"--series", id, "--search", "jazz example"}, now)
	if err != nil || len(rows) != 1 || !rows[0].Cancelled {
		t.Fatalf("unexpected filtered rows: %+v %v", rows, err)
	}
}

func TestBroadcastScoreAndClipUseRecordedPCMOffsets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "program.wav")
	rundown := filepath.Join(dir, "rundown.json")
	if err := saveStateJSON(rundown, broadcastRundown{Segments: []broadcastSegment{{Title: "Opening", Seconds: 2, Kind: "audio"}}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	record, err := openBroadcastRecording(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := record.event("cue", 1, now); err != nil {
		t.Fatal(err)
	}
	if _, err := record.Write(make([]byte, airingBytesPerSecond)); err != nil {
		t.Fatal(err)
	}
	if err := record.event("stopped", 1, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := record.close(io.Discard); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reviewAiring([]string{path, rundown}, strings.NewReader(""), &out); err != nil ||
		!strings.Contains(out.String(), "-1000 ms") || !strings.Contains(out.String(), "1s digital silence") {
		t.Fatalf("%s %v", &out, err)
	}
	clip := filepath.Join(dir, "clip.wav")
	if err := reviewAiring([]string{path, "--clip", "250ms", "750ms", clip}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	file, size, err := openAiringWAV(clip)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if size != airingBytesPerSecond/2 {
		t.Fatalf("clip size: %d", size)
	}
}

func TestUnattendedRecoveryEncodesRemainingApprovedAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	input := filepath.Join(t.TempDir(), "fixture.ogg")
	if err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "lavfi", "-i", "anullsrc", "-t", "4", "-c:a", "libopus", input).Run(); err != nil {
		t.Fatal(err)
	}
	received := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- body
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	address, err := url.Parse(server.URL + "/recovery")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	calls := 0
	airing := broadcastAiring{Start: start, End: start.Add(4 * time.Second), Recovery: []broadcastRecoverySlot{
		{Start: 0, End: 2 * time.Second, Action: "fallback", Fallback: 2},
		{Start: 2 * time.Second, End: 4 * time.Second, Action: "stop"},
	}}
	err = sendRecoverableBroadcast(ctx, input, airing, io.Discard, func(ctx context.Context, path string, duration time.Duration) error {
		calls++
		if calls == 1 {
			return errBroadcastSourceInterrupted
		}
		data, err := os.ReadFile(path)
		if err != nil || path == input || !bytes.HasPrefix(data, []byte("OggS")) || duration <= 0 || duration >= 4*time.Second {
			return fmt.Errorf("unexpected prepared recovery audio: %v", err)
		}
		return sendPreparedBroadcast(ctx, address, "source", "fixture", path, duration, io.Discard)
	})
	if err != nil || calls != 2 {
		t.Fatalf("recovery sends: %d, %v", calls, err)
	}
	select {
	case audio := <-received:
		if !bytes.Contains(audio, []byte("OpusHead")) {
			t.Fatal("recovery did not deliver playable Opus")
		}
	default:
		t.Fatal("source received no recovered audio")
	}
}

func TestOfflineRecoveryRelinksVerifiedPartialWithoutLosingProtection(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{ID: "fixture", URI: "https://example.com/fixture.wav", Source: source.Source{Kind: source.KindPodcast, URI: "https://example.com/feed"}}, Title: "Fixture"}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := rememberOfflineJob(path, item); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".partial", smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".keep", nil, 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := inspectOfflineFile(path + ".partial")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSuffix(filepath.Base(path), ".audio")
	if err := recoverOfflineDownload([]string{id, "--apply", digest.SHA256}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, size := localPodcastEpisode(item); size != digest.Size || !episodeProtected(item) {
		t.Fatal("recovery did not preserve the episode and protection")
	}
}

func TestPreferredAudioDeviceFallsBackWhenMissing(t *testing.T) {
	devices := []mpv.AudioDevice{{Name: "fixture/headphones"}}
	if selected, found := selectPlaybackOutput(devices, "fixture/headphones"); !found || selected != "fixture/headphones" {
		t.Fatal(selected, found)
	}
	if selected, found := selectPlaybackOutput(devices, "fixture/removed"); found || selected != "auto" {
		t.Fatal(selected, found)
	}
}

func TestSetComparisonUsesCapturedPlanAndReason(t *testing.T) {
	setStationImportConfig(t)
	path, err := appConfigPath("dj-set-recaps.json")
	if err != nil {
		t.Fatal(err)
	}
	recap := setRecap{Name: "Fixture", FinishReason: "Stopped by listener.",
		Plan:    [3]setStagePlan{{Source: "queue Example", Duration: 5 * time.Minute, Energy: 3}},
		Results: [3]setStageResult{{QueueUnavailable: true}}}
	if err := saveStateJSON(path, []setRecap{recap}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := compareDJSetRecap("fixture", &out); err != nil ||
		!strings.Contains(out.String(), "queue unavailable") || !strings.Contains(out.String(), "Stopped by listener") {
		t.Fatalf("missing plan or reason: %s %v", &out, err)
	}
}
