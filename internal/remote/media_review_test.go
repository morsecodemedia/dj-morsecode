package remote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestMediaReviewTraversesPlaylistsWithoutReadingAudio(t *testing.T) {
	var mediaGets atomic.Int32
	untrusted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("followed a private destination on a different origin")
	}))
	defer untrusted.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/main.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			fmt.Fprintln(w, "#EXTM3U\n/nested.m3u8")
		case "/nested.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			fmt.Fprintln(w, "#EXTM3U\n/media")
		case "/bad.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			fmt.Fprintln(w, "#EXTM3U\n"+untrusted.URL+"/media")
		case "/media":
			w.Header().Set("Content-Type", "audio/mpeg")
			if r.Method == http.MethodGet {
				mediaGets.Add(1)
			}
		}
	}))
	defer server.Close()
	result, err := ReviewMedia(context.Background(), server.URL+"/main.m3u8", server.URL)
	if err != nil || result.References != 2 || !result.Playlist || mediaGets.Load() != 0 {
		t.Fatalf("review %+v, %v, audio GETs %d", result, err, mediaGets.Load())
	}
	if _, err := ReviewMedia(context.Background(), server.URL+"/bad.m3u8", server.URL); err == nil {
		t.Fatal("review accepted an untrusted private reference")
	}
}
