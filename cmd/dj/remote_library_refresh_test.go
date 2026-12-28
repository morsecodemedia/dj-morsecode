package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type fixtureRemoteCatalog []source.MediaItem

func (c fixtureRemoteCatalog) CatalogSource() source.Source {
	return source.Source{Kind: source.KindJellyfin, ID: "fixture", URI: "https://fixture.example"}
}

func (c fixtureRemoteCatalog) CatalogTrackPage(_ context.Context, offset, limit int) ([]source.MediaItem, int, error) {
	page := c[offset:min(len(c), offset+limit)]
	return page, len(page), nil
}

func TestRemoteCatalogRefreshAcrossPages(t *testing.T) {
	setStationImportConfig(t)
	catalog := make(fixtureRemoteCatalog, 103)
	for i := range catalog {
		id := fmt.Sprint(i)
		catalog[i] = source.MediaItem{Kind: source.MediaTrack, Title: "Fixture", Ref: source.ItemRef{ID: id, Source: catalog.CatalogSource()}}
	}
	ctx := context.Background()
	if first, _, err := refreshRemoteCatalog(ctx, catalog, true, false); err != nil || first.Added != 103 {
		t.Fatalf("first refresh %+v, %v", first, err)
	}
	catalog[0].Title = "Edited fixture"
	catalog = catalog[:102]
	catalog[101].Ref.ID = "new-id"
	for range 2 {
		delta, _, err := refreshRemoteCatalog(ctx, catalog, false, false)
		if err != nil || delta.Added != 1 || delta.Changed != 1 || delta.Removed != 2 || delta.Unchanged != 100 {
			t.Fatalf("preview %+v, %v", delta, err)
		}
	}
}

type fixtureRevisionCatalog struct {
	fixtureRemoteCatalog
	revision string
	pages    int
}

func (c *fixtureRevisionCatalog) CatalogRevision(context.Context) string { return c.revision }

func (c *fixtureRevisionCatalog) CatalogTrackPage(ctx context.Context, offset, limit int) ([]source.MediaItem, int, error) {
	c.pages++
	return c.fixtureRemoteCatalog.CatalogTrackPage(ctx, offset, limit)
}

func TestRemoteCatalogSkipsOnlyKnownUnchangedRevision(t *testing.T) {
	setStationImportConfig(t)
	client := &fixtureRevisionCatalog{revision: "scan-one", fixtureRemoteCatalog: fixtureRemoteCatalog{
		{Kind: source.MediaTrack, Title: "Fixture", Ref: source.ItemRef{ID: "track"}},
	}}
	if report, skipped, err := refreshRemoteCatalog(t.Context(), client, true, true); err != nil || skipped || report.Added != 1 {
		t.Fatalf("baseline=%+v, %t, %v", report, skipped, err)
	}
	if report, skipped, err := refreshRemoteCatalog(t.Context(), client, false, true); err != nil || !skipped || report.Unchanged != 1 || client.pages != 1 {
		t.Fatalf("unchanged=%+v, %t, %v, pages=%d", report, skipped, err, client.pages)
	}
	client.revision = ""
	if report, skipped, err := refreshRemoteCatalog(t.Context(), client, false, true); err != nil || skipped || report.Unchanged != 1 || client.pages != 2 {
		t.Fatalf("unknown=%+v, %t, %v, pages=%d", report, skipped, err, client.pages)
	}
}
