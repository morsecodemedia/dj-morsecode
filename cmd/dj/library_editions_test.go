package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestLibraryEditionsReadsBeyondPreviewAndKeepsProviderEditionsSeparate(t *testing.T) {
	catalog := make(fixtureRemoteCatalog, 1105)
	for i := range catalog {
		catalog[i] = source.MediaItem{Kind: source.MediaTrack, Title: "Fixture", Album: "Other album", Ref: source.ItemRef{
			ID: fmt.Sprint(i), Source: catalog.CatalogSource(),
		}}
	}
	for i, id := range []string{"edition-a", "edition-b", ""} {
		item := &catalog[1100+i]
		item.Album, item.Artist, item.AlbumID = "Album fixture", "Artist fixture", id
	}
	results, err := readCatalogEditionTracks(t.Context(), catalog)
	if err != nil || len(results) != len(catalog) {
		t.Fatalf("catalog returned %d tracks, %v", len(results), err)
	}
	other := results[1100]
	other.Ref.Source.Kind, other.Ref.Source.ID = source.KindNavidrome, "other"
	results = append(results, other)
	var output bytes.Buffer
	if err := renderLibraryEditions(results, "album fixture", &output); err != nil {
		t.Fatal(err)
	}
	body := output.String()
	if strings.Count(body, `"Album fixture" ·`) != 4 || strings.Count(body, `edition "edition-a"`) != 2 ||
		!strings.Contains(body, `edition unknown · track "1102"`) || strings.Contains(body, "fixture.example") {
		t.Fatalf("wrong edition grouping or private origin exposed: %s", body)
	}
}

func TestLibraryEditionArtistMatchIncludesGuestTracks(t *testing.T) {
	src := source.Source{Kind: source.KindJellyfin, ID: "fixture"}
	tracks := []source.MediaItem{
		{Kind: source.MediaTrack, Ref: source.ItemRef{Source: src, ID: "1"}, AlbumID: "edition", Album: "Compilation", Artist: "Matched artist", Title: "First", TrackNumber: 1},
		{Kind: source.MediaTrack, Ref: source.ItemRef{Source: src, ID: "2"}, AlbumID: "edition", Album: "Compilation", Artist: "Guest", Title: "Second", TrackNumber: 2},
	}
	var out bytes.Buffer
	if err := renderLibraryEditions(tracks, "matched artist", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"First"`) || !strings.Contains(out.String(), `"Second"`) {
		t.Fatalf("edition omitted tracks from the matched album: %s", out.String())
	}
}
