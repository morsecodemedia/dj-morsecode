package applemusic

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchUsesConfiguredStorefrontAndOnlyReturnsOfficialLinks(t *testing.T) {
	official := "https://music.apple.com/gb/album/example/123"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/catalog/gb/search" || r.URL.Query().Get("term") != "Björk & Co" ||
			r.URL.Query().Get("types") != "songs,albums" || r.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Errorf("unexpected catalog request: %s", r.URL)
		}
		fmt.Fprintf(w, `{"results":{"songs":{"data":[
			{"attributes":{"name":"Example song","artistName":"Example artist","url":%q}},
			{"attributes":{"name":"Spoof","url":"https://music.apple.com.example.org/gb/song/100"}},
			{"attributes":{"name":"Wrong region","url":"https://music.apple.com/us/song/100"}}
		]},"albums":{"data":[{"attributes":{"name":"Example album","url":%q}}]}}}`, official+"?i=456&at=tracking", official)
	}))
	defer server.Close()
	catalog, err := New("fixture-token", " GB ")
	if err != nil {
		t.Fatal(err)
	}
	catalog.base, catalog.client = server.URL, server.Client()
	items, err := catalog.Search(t.Context(), "Björk & Co")
	if err != nil || len(items) != 2 || items[0].Kind != "song" || items[0].URL != official+"?i=456" || items[1].Kind != "album" {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

func TestCatalogConfigurationAndProviderErrors(t *testing.T) {
	if catalog, err := New("", ""); catalog != nil || err != nil {
		t.Fatalf("missing token should disable search: %v", err)
	}
	if _, err := New("fixture-token", "en-US"); err == nil {
		t.Fatal("accepted non-storefront locale")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("term") {
		case "expired":
			w.WriteHeader(http.StatusUnauthorized)
		case "unavailable":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusTooManyRequests)
		}
		_, _ = fmt.Fprint(w, "fixture-token")
	}))
	defer server.Close()
	catalog, err := New("fixture-token", "")
	if err != nil {
		t.Fatal(err)
	}
	catalog.base, catalog.client = server.URL, server.Client()
	for term, want := range map[string]string{
		"expired":     "developer token",
		"unavailable": "storefront",
		"busy":        "rate limit",
	} {
		_, err := catalog.Search(t.Context(), term)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "fixture-token") {
			t.Errorf("%s error = %v", term, err)
		}
	}
}
