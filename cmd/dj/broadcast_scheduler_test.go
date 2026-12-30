package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBroadcastOccurrenceKeepsLocalTimeAcrossDST(t *testing.T) {
	first, err := time.Parse(time.RFC3339, "2030-03-03T09:00:00-05:00")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := broadcastOccurrences(broadcastPlan{Start: first, End: first.Add(time.Hour)}, "America/New_York", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[1].Start.Format(time.RFC3339) != "2030-03-10T09:00:00-04:00" ||
		rows[2].End.Format(time.RFC3339) != "2030-03-17T10:00:00-04:00" {
		t.Fatalf("unexpected weekly airings: %+v", rows)
	}
}

func TestScheduledBroadcastClaimsBeforeSendingAndNeverReplays(t *testing.T) {
	setStationImportConfig(t)
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	newSlot := func(name, status string, start time.Time) broadcastAiring {
		return broadcastAiring{Plan: name, Status: status, Start: start, End: start.Add(time.Hour)}
	}
	due := newSlot("due", "scheduled", now)
	interrupted := newSlot("interrupted", "sending", now.Add(-time.Minute))
	missed := newSlot("missed", "scheduled", now.Add(-time.Minute))
	future := newSlot("future", "scheduled", now.Add(time.Hour))
	state := map[string]broadcastAiring{}
	for _, entry := range []broadcastAiring{due, interrupted, missed, future} {
		state[broadcastAiringKey(entry)] = entry
	}
	if err := saveStateJSON(path, state); err != nil {
		t.Fatal(err)
	}
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var sent atomic.Int32
	go func() {
		done <- runDueBroadcast(t.Context(), now, io.Discard, func(_ context.Context, entry broadcastAiring) error {
			sent.Add(1)
			close(entered)
			<-release
			return nil
		})
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("worker failed to start: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("worker stalled")
	}
	active, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil || active[broadcastAiringKey(due)].Status != "sending" {
		close(release)
		t.Fatalf("claim was not persisted before the send: %v", err)
	}
	second := func(context.Context, broadcastAiring) error { sent.Add(1); return nil }
	if err := runDueBroadcast(t.Context(), now, io.Discard, second); err != nil {
		close(release)
		t.Fatal(err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := runDueBroadcast(t.Context(), now.Add(time.Second), io.Discard, second); err != nil {
		t.Fatal(err)
	}
	reopened, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil || sent.Load() != 1 || reopened[broadcastAiringKey(due)].Status != "completed" ||
		reopened[broadcastAiringKey(interrupted)].Status != "interrupted" ||
		reopened[broadcastAiringKey(missed)].Status != "missed" || reopened[broadcastAiringKey(future)].Status != "scheduled" {
		t.Fatalf("unexpected recovered broadcast schedule: %v, sends=%d, rows=%+v", err, sent.Load(), reopened)
	}
}

func TestArmedBroadcastUsesPreparedAudioAfterRundownMoves(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	setStationImportConfig(t)
	dir := t.TempDir()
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
	paths := map[string][]byte{
		"fixture.wav":      smokeWAV(),
		"rundown.json":     []byte(`{"Name":"Prepared fixture","SlotSeconds":1,"Segments":[{"Kind":"audio","Title":"Fixture","File":"fixture.wav","Seconds":1,"ApprovedForBroadcast":true}]}`),
		"destination.json": []byte(fmt.Sprintf(`{"URL":%q}`, server.URL+"/scheduled.ogg")),
	}
	for name, data := range paths {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now().Add(time.Minute).Truncate(time.Second)
	rundown := filepath.Join(dir, "rundown.json")
	if err := saveBroadcastPlan([]string{"prepared", start.Format(time.RFC3339), rundown}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := armBroadcast(t.Context(), []string{"prepared", filepath.Join(dir, "destination.json")},
		strings.NewReader("yes\n"), io.Discard, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(rundown, rundown+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := runDueBroadcast(t.Context(), start, io.Discard, func(ctx context.Context, entry broadcastAiring) error {
		return sendArmedBroadcast(ctx, entry, "fixture", io.Discard)
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case body := <-received:
		if !bytes.HasPrefix(body, []byte("OggS")) || !bytes.Contains(body, []byte("OpusHead")) {
			t.Fatal("scheduled stream was not encoded as Ogg Opus")
		}
	default:
		t.Fatal("scheduled stream was not received")
	}
}
