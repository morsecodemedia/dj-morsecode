package main

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func rehearseAudiobookMigration(oldID, newID string, out io.Writer) error {
	before, after, err := reviewedAudiobookMapping(oldID, newID)
	if err != nil {
		return err
	}

	path, err := bookProgressPath()
	if err != nil {
		return err
	}
	progress, err := readAudiobookPartProgress(path)
	if err != nil {
		return err
	}
	book := progress[before.Key]
	var issues error
	for i, item := range before.Items {
		replacement := after.Items[i]
		fmt.Fprintf(out, "Part %d · %q → %q\n", i+1, item.Ref.ID, replacement.Ref.ID)
		if err := audiobookReplacement([]string{mediaBookmarkItemKey(item), mediaBookmarkItemKey(replacement)}, nil, out); err != nil {
			fmt.Fprintf(out, "  Review required · %s\n", safeDiagnostic(err.Error()))
			issues = errors.Join(issues, fmt.Errorf("part %d needs manual review", i+1))
		}
		if item.Ref.ID == book.Checkpoint {
			fmt.Fprintln(out, "  Current book checkpoint maps to this part.")
		}
		if at, ok := book.Completed[item.Ref.ID]; ok {
			fmt.Fprintf(out, "  Completed %s\n", at.Format("2006-01-02"))
		}
	}
	return issues
}

func reviewedAudiobookMapping(oldID, newID string) (audiobookParts, audiobookParts, error) {

	roots, err := configuredLocalLibraries()
	if err != nil {
		return audiobookParts{}, audiobookParts{}, err
	}
	m := model{MusicRoots: roots, MusicDirectory: configuredMusicDirectory(), ObservationHistory: observation.OpenUserListeningSink()}
	current := m.cachedMusic(loadLocalIndex(localIndexPath()))
	known := slices.Clone(current)
	for _, entry := range m.listeningEntries() {
		if entry.Kind == history.KindMedia && entry.Media.Kind == source.MediaAudiobook && !slices.ContainsFunc(known, func(item source.MediaItem) bool { return progressKey(item) == progressKey(entry.Media) }) {
			known = append(known, entry.Media)
		}
	}
	old := slices.IndexFunc(known, func(item source.MediaItem) bool {
		return item.Kind == source.MediaAudiobook && mediaBookmarkItemKey(item) == oldID
	})
	next := slices.IndexFunc(current, func(item source.MediaItem) bool {
		return item.Kind == source.MediaAudiobook && mediaBookmarkItemKey(item) == newID
	})
	if old < 0 || next < 0 {
		return audiobookParts{}, audiobookParts{}, fmt.Errorf("use part IDs from dj audiobook-replacement list")
	}
	before, after := localBookGroup(known, known[old]), localBookGroup(current, current[next])
	if before.Key == after.Key {
		return audiobookParts{}, audiobookParts{}, fmt.Errorf("select two distinct books")
	}
	if len(before.Items) != len(after.Items) {
		return audiobookParts{}, audiobookParts{}, fmt.Errorf("book part counts differ (%d and %d)", len(before.Items), len(after.Items))
	}
	return before, after, nil
}
