package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestRecordingConnectionsFindExactRemoteCopies(t *testing.T) {
	const id = "094026e1-5890-45bf-8597-f26a9bcfc2f1"
	const title = "Fixture recording"
	const jellyItem = "11111111111111111111111111111111"
	const jellyWrong = "22222222222222222222222222222222"
	var navLookups, jellyLookups atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Users/AuthenticateByName":
			fmt.Fprint(w, `{"AccessToken":"fixture-token","User":{"Id":"44444444444444444444444444444444"}}`)
		case "/Items":
			jellyLookups.Add(1)
			if query := r.URL.Query(); query.Get("SearchTerm") != title || query.Get("Fields") != "ProviderIds" {
				t.Error("Jellyfin request omitted title or identifiers")
			}
			fmt.Fprintf(w, `{"Items":[
				{"Id":%q,"Type":"Audio","Name":%q,"ProviderIds":{"MusicBrainzRecording":%q}},
				{"Id":%q,"Type":"Audio","Name":%q,"ProviderIds":{"MusicBrainzTrack":%q}}
			]}`, jellyItem, title, strings.ToUpper(id), jellyWrong, title, id)
		case "/rest/search3":
			navLookups.Add(1)
			if r.URL.Query().Get("query") != id {
				t.Error("Navidrome request did not use exact MBID search")
			}
			fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[
				{"id":"nav-exact","title":%q,"musicBrainzId":%q,"mediaType":"song"},
				{"id":"nav-untagged","title":%q,"mediaType":"song"},
				{"id":"nav-non-song","title":%q,"musicBrainzId":%q,"mediaType":"album"}
			]}}}`, title, id, title, title, id)
		default:
			t.Errorf("unexpected request %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	jelly, closeJelly, err := jellyfin.OpenNamed("jelly-fixture", server.URL, "fixture-user", "fixture-password")
	if err != nil {
		t.Fatal(err)
	}
	defer closeJelly()
	nav, closeNav, err := navidrome.OpenNamed("nav-fixture", server.URL, "fixture-key")
	if err != nil {
		t.Fatal(err)
	}
	defer closeNav()

	connections := []metadata.RecordingConnection{
		{Name: title, URL: "https://musicbrainz.org/recording/" + id},
		{Name: title, URL: "https://musicbrainz.org/recording/" + id},
		{Name: title, URL: "https://musicbrainz.org/work/" + id},
	}
	copies, limited, incomplete := resolveRemoteRecordingCopies(t.Context(), connections, []remoteRecordingFinder{jelly, nav})
	items := copies[id]
	if limited || incomplete || len(copies) != 1 || len(items) != 2 ||
		items[0].Ref.ID != jellyItem || items[0].Ref.Source.ID != "jelly-fixture" ||
		items[1].Ref.ID != "nav-exact" || items[1].Ref.Source.ID != "nav-fixture" ||
		jellyLookups.Load() != 1 || navLookups.Load() != 1 {
		t.Fatalf("unexpected remote copies: %+v, limited=%v incomplete=%v", copies, limited, incomplete)
	}
	if _, err := jelly.PlaybackURL(items[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := nav.PlaybackURL(items[1]); err != nil {
		t.Fatal(err)
	}
}

type failingRecordingLibrary struct{}

func (failingRecordingLibrary) FindRecording(context.Context, string, string) ([]source.MediaItem, error) {
	return nil, io.ErrUnexpectedEOF
}

func TestRecordingConnectionsReportingPartialRemoteFailure(t *testing.T) {
	const id = "094026e1-5890-45bf-8597-f26a9bcfc2f1"
	copies, _, incomplete := resolveRemoteRecordingCopies(t.Context(),
		[]metadata.RecordingConnection{{Name: "Fixture recording", URL: "https://musicbrainz.org/recording/" + id}},
		[]remoteRecordingFinder{failingRecordingLibrary{}})
	if len(copies) != 0 || !incomplete {
		t.Fatalf("failed lookup reported as complete: %+v", copies)
	}
}
