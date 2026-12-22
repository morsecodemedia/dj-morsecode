package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestStationAuditReportsRedirectsAndFailedBackups(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/primary", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/stream", http.StatusFound)
	})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/backup", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	var out bytes.Buffer
	if err := auditStations([]radio.Station{{
		ID: "fixture", StreamURL: server.URL + "/primary", BackupURLs: []string{server.URL + "/backup"},
	}}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{server.URL + "/stream", "(redirect count 1)", "reachable (HTTP 200", "FAILED (\"HTTP 503\")"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in audit: %s", want, &out)
		}
	}
}
