package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestIPRDDirectorySearchAndCache(t *testing.T) {
	const fixture = `{"version":"1.0","stations":[
		{"id":"id-regional","name":"Regional Station","country":"Indonesia","language":["Indonesian","Sundanese"],"genres":["Community radio"],"source":"streams/id/id.m3u","website":"https://regional.example/","streams":[{"url":"https://regional.example/live","format":"MP3","bitrate":128}]},
		{"id":"fr-other","name":"Other Station","country":"France","language":"French","source":"streams/fr/fr.m3u","streams":[{"url":"https://user@invalid.example/live"},{"url":"https://other.example/live"}]},
		{"id":"duplicate","name":"Duplicate Station","streams":[{"url":"https://regional.example:443/live"}]},
		{"id":"restricted","name":"Restricted Station","streams":[{"url":"https://ice1.somafm.com/groovesalad-128-mp3"}]}
	]}`
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(fixture))
	}))
	defer server.Close()
	cache := filepath.Join(t.TempDir(), "iprd.json")
	find := func(field, query string) []directoryStation {
		t.Helper()
		results, err := findCachedDirectoryStations(t.Context(), server.Client(), server.URL, cache, field, query, "IPRD", downloadIPRDDirectory)
		if err != nil || len(results.Stations) != 1 {
			t.Fatalf("%s %s: %+v, %v", field, query, results, err)
		}
		return results.Stations
	}
	match := find("language", "Sundanese")[0]
	if match.ID != "id-regional" || match.CountryCode != "ID" || match.URL != "https://regional.example/live" {
		t.Fatalf("unexpected result %+v", match)
	}
	if got := find("name", "Other Station")[0]; got.URL != "https://other.example/live" || got.Language != "French" {
		t.Fatalf("unexpected stream or language %+v", got)
	}
	find("country", "ID")
	find("genre", "community")
	if calls != 1 {
		t.Fatalf("expected one catalog request with caching, got %d", calls)
	}
}
