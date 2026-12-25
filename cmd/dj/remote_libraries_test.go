package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestNamedLibrariesOnSameServerRouteBySourceID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("apiKey")
		fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"shared","title":%q}]},"album":{"song":[{"id":"shared","title":%q}]}}}`, key, key)
	}))
	defer srv.Close()

	first, closeFirst, err := navidrome.OpenNamed("one", srv.URL, "key-one")
	if err != nil {
		t.Fatal(err)
	}
	defer closeFirst()
	second, closeSecond, err := navidrome.OpenNamed("two", srv.URL, "key-two")
	if err != nil {
		t.Fatal(err)
	}
	defer closeSecond()
	m := model{ExtraRemoteLibraries: remoteLibraries{Navidrome: []*navidrome.Client{first, second}}}
	library := m.remoteSearch(source.KindNavidrome)
	items, err := library.Search(context.Background(), "name")
	if err != nil || len(items) != 2 {
		t.Fatalf("got %v, %v", items, err)
	}
	for index, item := range items {
		client := []*navidrome.Client{first, second}[index]
		if m.navidromeFor(item) != client || !client.Owns(item) {
			t.Fatalf("wrong route for %v", item.Ref)
		}
		target, err := client.PlaybackURL(item)
		if err != nil || target == "" {
			t.Fatalf("could not route playback: %v", err)
		}
		item.Kind = source.MediaAlbum
		children, err := library.Children(context.Background(), item)
		if err != nil || len(children) != 1 || children[0].Ref.Source != item.Ref.Source {
			t.Fatalf("children crossed library boundaries: %v, %v", children, err)
		}
	}
}

func TestYouTubeMusicPlaylistHandoffKeepsTrackAndPlaylistDistinct(t *testing.T) {
	item, err := parseMusicLink("https://www.youtube.com/watch?v=ABCDEFGHIJK&list=PLdjmorsecode")
	if err != nil || item.URL != "https://music.youtube.com/watch?v=ABCDEFGHIJK" || item.PlaylistID != "PLdjmorsecode" {
		t.Fatalf("track with context: %+v, %v", item, err)
	}
	playlist, err := parseMusicLink("https://www.youtube.com/playlist?list=PLdjmorsecode")
	if err != nil || playlist.URL != "https://music.youtube.com/playlist?list=PLdjmorsecode" || playlist.filename() == item.filename() {
		t.Fatalf("playlist: %+v, %v", playlist, err)
	}
}
