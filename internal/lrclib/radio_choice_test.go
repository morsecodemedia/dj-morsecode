package lrclib

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReviewedRadioRecordStillRequiresRecordingEvidence(t *testing.T) {
	matches := []Result{
		{ID: 41, ArtistName: "Fixture", TrackName: "Track", AlbumName: "Studio", Duration: 90, SyncedLyrics: "[00:01.000]First cue"},
		{ID: 42, ArtistName: "Fixture", TrackName: "Track", AlbumName: "Studio", Duration: 90, SyncedLyrics: "[00:02.000]Different cue"},
		{ID: 43, ArtistName: "Fixture", TrackName: "Track", AlbumName: "Live", Duration: 90, SyncedLyrics: "[00:01.000]Alternate"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(matches)
	}))
	defer server.Close()
	c := Client{BaseURL: server.URL, HTTPClient: server.Client()}
	for _, f := range []struct{ preferred, want int }{{42, 42}, {43, 0}, {0, 0}} {
		got, err := c.FindPreferredRadioLyrics(t.Context(), "Fixture", "Track", "Studio", 90*time.Second, f.preferred)
		if err != nil || got.RecordID != f.want || got.Timed != (f.want != 0) {
			t.Fatalf("preferred %d: %+v %v", f.preferred, got, err)
		}
	}
}
