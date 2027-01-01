package metadata

import (
	"strconv"
	"testing"
	"time"
)

func TestEnrichmentStorePutAndGet(
	t *testing.T,
) {

	store := NewEnrichmentStore()

	match := EnrichmentMatch{
		Track: CanonicalTrack{
			Artist: "Hozier",
			Title:  "Too Sweet",
			Identifiers: []Identifier{
				{
					Scheme: IdentifierMusicBrainz,
					Value:  "recording-id",
				},
			},
		},
		Provider:   "musicbrainz",
		Confidence: 1,
	}

	store.Put(
		"Hozier",
		"Too Sweet",
		match,
	)

	actual, ok := store.Get(
		"HOZIER",
		" too sweet ",
	)
	if !ok {

		t.Fatal(
			"expected cached enrichment match",
		)

	}

	if actual.Track.Artist != "Hozier" {

		t.Errorf(
			"expected artist %q, got %q",
			"Hozier",
			actual.Track.Artist,
		)

	}

	if len(actual.Track.Identifiers) != 1 {

		t.Fatalf(
			"expected one identifier, got %d",
			len(actual.Track.Identifiers),
		)

	}

}

func TestEnrichmentStoreMiss(
	t *testing.T,
) {

	store := NewEnrichmentStore()

	_, ok := store.Get(
		"Hozier",
		"Too Sweet",
	)

	if ok {

		t.Fatal(
			"expected enrichment cache miss",
		)

	}

}

func TestPlaybackEnrichmentSeparatesAlbumAndDuration(t *testing.T) {
	store := NewEnrichmentStore()
	studio := PlaybackItem{Artist: "Artist", Title: "Song", Album: "Studio album", Duration: 220 * time.Second}
	match := EnrichmentMatch{Provider: "fixture", Duration: 220 * time.Second}
	store.PutPlayback(studio, match)
	if _, ok := store.GetPlayback(studio); !ok {
		t.Fatal("studio match missing")
	}
	for _, other := range []PlaybackItem{
		{Artist: studio.Artist, Title: studio.Title, Album: "Live album", Duration: studio.Duration},
		{Artist: studio.Artist, Title: studio.Title, Album: studio.Album, Duration: 170 * time.Second},
		{Artist: studio.Artist, Title: studio.Title},
	} {
		if _, ok := store.GetPlayback(other); ok {
			t.Fatalf("studio match crossed recording versions: %+v", other)
		}
	}
}

func TestEnrichmentStoreBoundsLongSessions(t *testing.T) {
	store := NewEnrichmentStore()
	for i := range 8 * enrichmentStoreLimit {
		store.Put("fixture", strconv.Itoa(i), EnrichmentMatch{Provider: "fixture"})
	}
	if len(store.matches) != enrichmentStoreLimit || len(store.order) != enrichmentStoreLimit {
		t.Fatalf("cache has %d entries and %d slots", len(store.matches), len(store.order))
	}
	if _, ok := store.Get("fixture", "0"); ok {
		t.Fatal("old track was not evicted")
	}
	if _, ok := store.Get("fixture", strconv.Itoa(8*enrichmentStoreLimit-1)); !ok {
		t.Fatal("newest track was not retained")
	}
}
