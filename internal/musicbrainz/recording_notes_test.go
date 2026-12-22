package musicbrainz

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func TestRecordingNotesFromMusicBrainzRelationships(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{
			"id": "fixture",
			"artist-credit": [{"artist":{"id":"billed","name":"Main Artist"}}],
			"relations": [
				{"type":"samples material","direction":"backward","recording":{"title":"Later Song"}},
				{"type":"samples material","direction":"forward","recording":{"title":"Earlier Song","artist-credit":[{"name":"Earlier Artist"}]}},
				{"type":"performance","direction":"forward","attributes":["cover"],"work":{"title":"Earlier Work"}},
				{"type":"performance","direction":"forward","attributes":[],"work":{"title":"Unmarked Work"}},
				{"type":"vocal","direction":"backward","artist":{"id":"billed","name":"Main Artist"}},
				{"type":"vocal","direction":"backward","artist":{"id":"guest","name":"Guest Artist"}},
				{"type":"vocal","direction":"backward","artist":{"id":"guest","name":"Guest Artist"}},
				{"type":"recorded at","direction":"backward","place":{"name":"Studio A"}},
				{"type":"mixed at","direction":"backward","place":{"name":"Studio B"}}
			]
		}`)
	}))
	defer server.Close()
	client := NewClient("dj-morsecode/test")
	client.baseURL = server.URL
	client.httpClient = server.Client()
	provider := NewContextProvider(client)

	result, ok, err := provider.Contextualize(context.Background(), metadata.CanonicalTrack{
		Identifiers: []metadata.Identifier{{Scheme: metadata.IdentifierMusicBrainz, Value: "fixture"}},
	})
	if err != nil || !ok {
		t.Fatalf("recording evidence without release context should be usable: ok=%v err=%v", ok, err)
	}
	var texts []string
	for _, note := range result.Notes {
		if note.Source != "MusicBrainz" || note.URL != "https://musicbrainz.org/recording/fixture" {
			t.Fatalf("incorrect source for note %+v", note)
		}
		texts = append(texts, note.Text)
	}
	want := []string{
		"This track samples “Earlier Song” by Earlier Artist.",
		"This recording is a cover of “Earlier Work.”",
		"Guest Artist contributed vocals to this track.",
		"Part of this recording was made at Studio A.",
	}
	if !slices.Equal(texts, want) {
		t.Fatalf("got %q, want %q", texts, want)
	}
}
