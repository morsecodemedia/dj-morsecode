package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func TestDJNoteCitationAuditUsesHeadersAndRedactsURLs(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodHead || r.URL.RawQuery != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
		case "/gone":
			w.WriteHeader(http.StatusGone)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()
	note := metadata.TrackNote{Source: "Publisher", URL: server.URL + "/old?token=private"}
	notes := []metadata.TrackNote{note, note, {Source: "Publisher", URL: server.URL + "/gone"}}
	var out bytes.Buffer
	if err := checkDJNoteCitations(t.Context(), server.Client(), notes, &out); err != nil {
		t.Fatal(err)
	}
	result := out.String()
	if calls.Load() != 3 || strings.Count(result, "redirected") != 2 || !strings.Contains(result, "missing") ||
		strings.Contains(result, "private") || strings.Contains(result, "/old") {
		t.Fatalf("unexpected audit result: %d requests, %s", calls.Load(), result)
	}
}
