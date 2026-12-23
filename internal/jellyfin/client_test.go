package jellyfin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const (
	fixtureUser   = "11111111111111111111111111111111"
	fixtureArtist = "22222222222222222222222222222222"
	fixtureAlbum  = "33333333333333333333333333333333"
	fixtureTrack  = "44444444444444444444444444444444"
	fixtureSecond = "55555555555555555555555555555555"
)

func TestLibraryAndAuthenticatedRangePlayback(t *testing.T) {
	var logins atomic.Int32
	var rejectFirst atomic.Bool
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("authenticated redirect was followed")
	}))
	defer redirect.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jellyfin/Users/AuthenticateByName" {
			logins.Add(1)
			var login struct{ Username, Pw string }
			if err := json.NewDecoder(r.Body).Decode(&login); err != nil || login.Username != "Listener" || login.Pw != "private fixture" {
				http.Error(w, "invalid login", 400)
				return
			}
			_, _ = io.WriteString(w, `{"AccessToken":"fixture-token","User":{"Id":"`+fixtureUser+`"}}`)
			return
		}
		if !strings.Contains(r.Header.Get("Authorization"), `Token="fixture-token"`) || r.URL.Query().Has("api_key") {
			http.Error(w, "missing authentication header", 401)
			return
		}
		switch r.URL.Path {
		case "/jellyfin/Items":
			query := r.URL.Query()
			if query.Get("UserId") != fixtureUser {
				t.Error("catalog query omitted account scope")
			}
			switch {
			case query.Get("AlbumArtistIds") == fixtureArtist:
				_, _ = io.WriteString(w, `{"Items":[{"Id":"`+fixtureAlbum+`","Type":"MusicAlbum","Name":"Album","AlbumArtist":"Artist"}],"TotalRecordCount":1}`)
			case query.Get("ParentId") == fixtureAlbum:
				_, _ = io.WriteString(w, `{"Items":[{"Id":"`+fixtureSecond+`","Type":"Audio","Name":"Second","IndexNumber":1,"ParentIndexNumber":2},{"Id":"`+fixtureTrack+`","Type":"Audio","Name":"First","IndexNumber":3,"ParentIndexNumber":1}],"TotalRecordCount":2}`)
			case query.Get("SearchTerm") == "Expired" && !rejectFirst.Swap(true):
				http.Error(w, "expired session", http.StatusUnauthorized)
			default:
				if query.Get("IncludeItemTypes") == "Audio" {
					_, _ = io.WriteString(w, `{"Items":[{"Id":"`+fixtureTrack+`","Type":"Audio","Name":"First","Artists":["Artist"]}]}`)
				} else {
					_, _ = io.WriteString(w, `{"Items":[{"Id":"`+fixtureArtist+`","Type":"MusicArtist","Name":"Artist"}]}`)
				}
			}
		case "/jellyfin/Audio/" + fixtureTrack + "/Lyrics":
			_, _ = io.WriteString(w, `{"Lyrics":[{"Text":"First line","Start":12500000},{"Text":"Second line","Start":25000000}]}`)
		case "/jellyfin/Audio/" + fixtureTrack + "/stream":
			if r.URL.Query().Get("Static") != "true" || r.Header.Get("Range") != "bytes=1-" {
				http.Error(w, "missing original media or range", 400)
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Content-Range", "bytes 1-2/3")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, "bc")
		case "/jellyfin/Audio/" + fixtureSecond + "/stream":
			http.Redirect(w, r, redirect.URL, http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	c, close, err := Open(server.URL+"/jellyfin/", "Listener", "private fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	artists, err := c.Browse(t.Context(), "Artist")
	if err != nil || len(artists) != 1 || artists[0].Kind != source.MediaArtist {
		t.Fatalf("artists: %+v %v", artists, err)
	}
	albums, err := c.Children(t.Context(), artists[0])
	if err != nil || len(albums) != 1 || albums[0].Ref.ID != fixtureAlbum {
		t.Fatalf("albums: %+v %v", albums, err)
	}
	tracks, err := c.Children(t.Context(), albums[0])
	if err != nil || len(tracks) != 2 || tracks[0].Ref.ID != fixtureTrack {
		t.Fatalf("album order: %+v %v", tracks, err)
	}

	song, err := c.Lyrics(t.Context(), tracks[0])
	if err != nil || len(song.Timeline) != 2 || song.Timeline[0].Time != 1250*time.Millisecond {
		t.Fatalf("server lyrics %+v, %v", song, err)
	}
	address, err := c.PlaybackURL(tracks[0])
	if err != nil || strings.Contains(address, "fixture-token") || tracks[0].Ref.URI != "" {
		t.Fatalf("unsafe playback address or identity: %v", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=1-")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || string(body) != "bc" || response.StatusCode != http.StatusPartialContent {
		t.Fatalf("playback: %d %q %v", response.StatusCode, body, err)
	}

	address, err = c.PlaybackURL(tracks[1])
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("redirect returned %d", response.StatusCode)
	}

	if items, err := c.Search(t.Context(), "Expired"); err != nil || len(items) != 1 || logins.Load() != 2 {
		t.Fatalf("expired session was not renewed: items=%+v err=%v logins=%d", items, err, logins.Load())
	}
	wrongAccount := tracks[0]
	wrongAccount.Ref.Source.ID = "somebody else"
	if _, err := c.PlaybackURL(wrongAccount); err == nil {
		t.Fatal("accepted another account's item")
	}
}

func TestRemoteJellyfinRequiresHTTPS(t *testing.T) {
	if client, _, err := Open("http://music.example.test", "listener", "password"); err == nil || client != nil {
		t.Fatal("accepted remote cleartext credentials")
	}
}
