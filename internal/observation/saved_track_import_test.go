package observation

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestUndoSavedTrackImportPreservesOtherAndLaterRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	stale := openListeningSink(path)
	writer := openListeningSink(path)
	if err := writer.SaveTrack(SavedTrack{Artist: "Artist", Title: "Existing"}); err != nil {
		t.Fatal(err)
	}
	batch := rand.Text()
	tracks := []SavedTrack{
		{Artist: "Artist", Title: "  EXISTING  "},
		{Artist: "Artist", Title: "Unchanged"},
		{Artist: "Artist", Title: "Edited"},
		{Artist: "Artist", Title: "Edited"},
	}
	if count, err := stale.ImportSavedTracks(batch, tracks); err != nil || count != 2 {
		t.Fatalf("import got %d, %v", count, err)
	}
	writer = openListeningSink(path)
	edited := SavedTrack{Artist: "Artist", Title: "Edited", Media: source.MediaItem{
		Kind: source.MediaTrack, Ref: source.ItemRef{Source: source.Source{Kind: source.KindLocal}, ID: "new.flac"},
	}}
	if err := writer.SaveTrack(edited); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.ImportSavedTracks(rand.Text(), []SavedTrack{{Artist: "Artist", Title: "Other import"}}); err != nil {
		t.Fatal(err)
	}
	plan, err := writer.PreviewSavedTrackImportUndo(batch)
	if err != nil || plan.Count != 2 {
		t.Fatalf("undo review got %d, %v", plan.Count, err)
	}
	if err := writer.RecordRadioListen(RadioTrackListen{StationID: "station", Artist: "Artist", Title: "A later listen", PlayedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := writer.ApplyDeletion(plan); err == nil {
		t.Fatal("stale undo should require a new review")
	}
	plan, err = writer.PreviewSavedTrackImportUndo(batch)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.ApplyDeletion(plan); err != nil {
		t.Fatal(err)
	}
	reopened := openListeningSink(path)
	if err := reopened.Err(); err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.SavedTrack("Artist", "Edited")
	if !ok || got.Media != edited.Media || reopened.IsTrackSaved("Artist", "Unchanged") ||
		!reopened.IsTrackSaved("Artist", "Existing") || !reopened.IsTrackSaved("Artist", "Other import") || len(reopened.RadioListens()) != 1 {
		t.Fatalf("undo left unexpected state: %+v, %+v", reopened.SavedTracks(), reopened.RadioListens())
	}
	plan, err = reopened.PreviewSavedTrackImportUndo(batch)
	if err != nil || plan.Count != 0 {
		t.Fatalf("repeated undo got %d, %v", plan.Count, err)
	}
}
