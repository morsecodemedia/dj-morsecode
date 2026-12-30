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
)

func TestPrerecordedBroadcastSendsOggOpusToLocalSource(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	t.Setenv("DJ_MORSECODE_BROADCAST_PASSWORD", "fixture-password")
	setStationImportConfig(t)
	dir := t.TempDir()
	var received []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "source" || password != "fixture-password" || r.Method != http.MethodPut ||
			r.URL.Path != "/fixture.ogg" || r.Header.Get("Content-Type") != "audio/ogg" ||
			r.Header.Get("Ice-Public") != "0" || len(r.TransferEncoding) != 0 || r.ContentLength <= 0 {
			t.Error("unexpected broadcast source request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var err error
		received, err = io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	inputs := map[string][]byte{
		"fixture.wav":      smokeWAV(),
		"destination.json": []byte(fmt.Sprintf(`{"URL":%q}`, server.URL+"/fixture.ogg")),
		"rundown.json":     []byte(`{"Name":"Fixture","SlotSeconds":1,"Segments":[{"Kind":"audio","Title":"Fixture","File":"fixture.wav","Seconds":1,"ApprovedForBroadcast":true}]}`),
	}
	for name, data := range inputs {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{filepath.Join(dir, "destination.json"), filepath.Join(dir, "rundown.json")}
	var out bytes.Buffer
	if err := publishPrerecordedBroadcast(t.Context(), args, strings.NewReader("no\n"), &out); err != nil || len(received) != 0 {
		t.Fatalf("declined broadcast unexpectedly reached the mount: %v", err)
	}
	out.Reset()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := publishPrerecordedBroadcast(ctx, args, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatalf("%v\n%s", err, &out)
	}
	server.Close()
	if !bytes.HasPrefix(received, []byte("OggS")) || !bytes.Contains(received, []byte("OpusHead")) ||
		strings.Contains(out.String(), "fixture-password") {
		t.Fatalf("expected sanitized confirmation and an Ogg Opus file, got %d bytes", len(received))
	}
}

func TestBroadcastSourceContinuesWritingAfterEarlySuccess(t *testing.T) {
	input := "synthetic opus payload"
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := rw.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"); err != nil {
			t.Error(err)
			return
		}
		if err := rw.Flush(); err != nil {
			t.Error(err)
			return
		}
		body := make([]byte, r.ContentLength)
		if _, err := io.ReadFull(rw, body); err != nil {
			t.Error(err)
			return
		}
		received <- string(body)
	}))
	defer server.Close()
	address, err := url.Parse(server.URL + "/fixture.ogg")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := sendBroadcastSource(ctx, address, "source", "fixture", strings.NewReader(input), int64(len(input)), io.Discard); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-received:
		if got != input {
			t.Fatalf("got unexpected source bytes %q", got)
		}
	case <-ctx.Done():
		t.Fatal("missing stream payload after early acknowledgement")
	}
}
