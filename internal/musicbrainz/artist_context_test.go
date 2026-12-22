package musicbrainz

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func TestArtistProfileUsesTheCreditedArtistID(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/artist/band-id" || r.URL.Query().Get("fmt") != "json" {
			t.Errorf("unexpected artist lookup: %s", r.URL)
		}
		_, _ = io.WriteString(w, `{
			"name":"Fixture Band", "type":"Group", "disambiguation":"electronic duo",
			"area":{"name":"United States"}, "begin-area":{"name":"Seattle"}, "life-span":{"begin":"2001"}
		}`)
	}))
	defer server.Close()
	client := NewClient("dj-morsecode/test")
	client.baseURL, client.httpClient = server.URL, server.Client()
	provider := NewArtistContextProvider(client)
	track := metadata.CanonicalTrack{Identifiers: Candidate(Recording{
		ID: "recording-id", artistCredits: []artistCreditResponse{{Name: "Fixture Band"}},
	}).Identifiers}
	if _, ok, err := provider.Contextualize(context.Background(), track); err != nil || ok {
		t.Fatalf("artist name without a credited ID shouldn't trigger a lookup: %v, %v", ok, err)
	}
	recording := Recording{ID: "recording-id", artistCredits: []artistCreditResponse{{Name: "Fixture Band"}}}
	recording.artistCredits[0].Artist.ID = "band-id"
	track.Identifiers = Candidate(recording).Identifiers
	for range 2 {
		result, ok, err := provider.Contextualize(context.Background(), track)
		if err != nil || !ok || result.Artist.BeginArea != "Seattle" || len(result.Notes) != 1 ||
			result.Notes[0].Text != "Fixture Band formed in 2001." || result.Notes[0].URL != "https://musicbrainz.org/artist/band-id" {
			t.Fatalf("unexpected artist profile: %+v, %v", result, err)
		}
	}
	if count := requests.Load(); count != 1 {
		t.Fatalf("repeated lookup hit MusicBrainz %d times", count)
	}
}
