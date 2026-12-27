package lrclib

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRadioMatchUsesTimingOnlyWithVersionEvidence(t *testing.T) {
	song := Result{ArtistName: "Fixture Artist", TrackName: "Fixture’s Song", AlbumName: "Fixture album", Duration: 216,
		PlainLyrics: "Test line", SyncedLyrics: "[00:12.345]Test line"}
	wrong := song
	wrong.TrackName += " (Live)"
	noVersion := MatchRadioLyrics([]Result{wrong, song}, "fixture artist", "Fixture's Song", "", 0)
	if noVersion.Timed || noVersion.Content != "Test line" {
		t.Fatalf("unknown version: %+v", noVersion)
	}
	known := MatchRadioLyrics([]Result{wrong, song}, "Fixture Artist", "Fixture's Song", "", 216*time.Second)
	if !known.Timed || known.Content != song.SyncedLyrics {
		t.Fatalf("known duration: %+v", known)
	}
	conflict := song
	conflict.PlainLyrics = "Another line"
	if got := MatchRadioLyrics([]Result{song, conflict}, "Fixture Artist", "Fixture's Song", "", 0); got.Content != "" {
		t.Fatalf("ambiguous result: %+v", got)
	}
}

func TestRadioSearchRetriesWithoutAlbumOnlyAfterCleanMiss(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		switch r.URL.Query().Get("album_name") {
		case "On-air album":
			fmt.Fprint(w, "[]")
		case "":
			fmt.Fprint(w, `[{"artistName":"Fixture Artist","trackName":"Fixture Song","duration":200,"plainLyrics":"Fixture line"}]`)
		default:
			t.Error(r.URL)
			http.Error(w, "unexpected album", 400)
		}
	}))
	defer server.Close()
	client := Client{BaseURL: server.URL, HTTPClient: server.Client()}
	matched, err := client.FindRadioLyrics(context.Background(), "Fixture Artist", "Fixture Song", "On-air album", 200*time.Second)
	if err != nil || count.Load() != 2 || matched.Content != "Fixture line" || matched.Timed {
		t.Fatalf("matched %+v, calls %d: %v", matched, count.Load(), err)
	}
}

func TestRadioIdenticalLyricsWithConflictingCueMapsStayPlain(t *testing.T) {
	a := Result{ArtistName: "Artist", TrackName: "Title", AlbumName: "Album", Duration: 200, SyncedLyrics: "[00:03.000]Fixture line"}
	b := a
	b.SyncedLyrics = "[00:15.000]Fixture line"
	got := MatchRadioLyrics([]Result{a, b}, "Artist", "Title", "Album", 200*time.Second)
	if got.Timed || got.Content != "Fixture line" {
		t.Fatalf("conflicting timings: %+v", got)
	}
	b.Duration = 204
	got = MatchRadioLyrics([]Result{a, b}, "Artist", "Title", "Album", 200*time.Second)
	if !got.Timed || got.Content != a.SyncedLyrics {
		t.Fatalf("nearest duration: %+v", got)
	}
}
