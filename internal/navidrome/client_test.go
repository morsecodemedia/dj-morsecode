package navidrome

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchAndStreamUseServerScopedIdentity(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apiKey") != "fixture-key" {
			http.Error(w, "missing API key", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/music/rest/search3":
			_, _ = io.WriteString(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"song/1","artist":"Artist","title":"Track"}]}}}`)
		case "/music/rest/stream":
			if r.URL.Query().Get("id") != "song/1" || r.Header.Get("Range") != "bytes=1-" {
				http.Error(w, "missing stream parameters", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Range", "bytes 1-2/3")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, "bc")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	client, close, err := Open(upstream.URL+"/music", "fixture-key")
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	items, err := client.Search(context.Background(), "Track")
	if err != nil || len(items) != 1 {
		t.Fatalf("search: %+v, %v", items, err)
	}
	if items[0].Ref.URI != "" {
		t.Fatalf("playback transport escaped into saved identity: %+v", items[0])
	}
	address, err := client.PlaybackURL(items[0])
	if err != nil || strings.Contains(address, "fixture-key") {
		t.Fatal("playback URL failed or contained API credentials")
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=1-")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || string(body) != "bc" || response.StatusCode != http.StatusPartialContent {
		t.Fatalf("stream: %d %q %v", response.StatusCode, body, err)
	}
}
