package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestXiphSearchCachesAcrossQueriesAndRetainsLastGoodListing(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) > 1 {
			http.Error(w, "directory is down", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`<directory>
			<entry><server_name>Jazz West</server_name><listen_url>https://example.com/west</listen_url><genre>Jazz</genre></entry>
			<entry><server_name>Jazz</server_name><listen_url>https://example.com/jazz</listen_url><server_type>audio/aac</server_type><bitrate>128000</bitrate></entry>
			<entry><server_name>Duplicate Jazz</server_name><listen_url>https://example.com/jazz</listen_url><genre>Jazz</genre></entry>
			<entry><server_name>Jazz without a stream</server_name><listen_url></listen_url><genre>Jazz</genre></entry>
		</directory>`))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "directory", "xiph.json")
	search := func(field, query string) directoryResults {
		t.Helper()
		results, err := findXiphStations(t.Context(), server.Client(), server.URL, path, field, query)
		if err != nil {
			t.Fatal(err)
		}
		return results
	}
	names := search("name", "jazz")
	if len(names.Stations) != 2 || names.Stations[0].Name != "Jazz" || names.Stations[0].details() != "aac • 128 kbps" {
		t.Fatalf("unexpected name results %+v", names)
	}
	genres := search("genre", "JAZZ")
	if len(genres.Stations) != 1 || genres.Stations[0].Name != "Jazz West" || requests.Load() != 1 {
		t.Fatalf("unexpected cached genre results %+v after %d requests", genres, requests.Load())
	}
	older := time.Now().Add(-2 * directoryCacheTTL)
	if err := os.Chtimes(path, older, older); err != nil {
		t.Fatal(err)
	}
	stale := search("genre", "Jazz")
	if len(stale.Stations) != 1 || !strings.Contains(stale.Notice, "cached") || requests.Load() != 2 {
		t.Fatalf("unexpected fallback results %+v after %d requests", stale, requests.Load())
	}
}

func TestDirectoryPickerSwitchesProviderAndFields(t *testing.T) {
	m := (model{Width: 100, Height: 30}).openStationDirectory()
	m.Directory.Field = 2
	m.Directory.Query = "jazz"
	m.Directory.Results = []directoryStation{{Name: "Old result"}}
	next, _ := m.updateDirectoryKey(tea.KeyMsg{Type: tea.KeyCtrlP})
	m = next.(model)
	d := m.Directory
	if d.Provider != 1 || d.Field != 0 || !d.Searching || len(d.Results) != 0 || d.Query != "jazz" {
		t.Fatalf("unexpected directory state after switch: %+v", d)
	}
	for range 2 {
		next, _ = m.updateDirectoryKey(tea.KeyMsg{Type: tea.KeyTab})
		m = next.(model)
	}
	if m.Directory.Field != 0 || !strings.Contains(m.renderStationDirectory(), "ICECAST / XIPH") {
		t.Fatalf("unexpected Xiph search view: %s", m.renderStationDirectory())
	}
}
