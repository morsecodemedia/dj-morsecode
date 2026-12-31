package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func locateAudiobookOffset(items []source.MediaItem, position time.Duration) (int, time.Duration, error) {
	if position < 0 {
		return 0, 0, fmt.Errorf("choose a non-negative book position")
	}
	for i, item := range items {
		if item.Duration <= 0 {
			return 0, 0, fmt.Errorf("part %d has no indexed duration", i+1)
		}
		if position < item.Duration {
			return i, position, nil
		}
		position -= item.Duration
	}
	return 0, 0, fmt.Errorf("position exceeds the book duration")
}

func audiobookNavigate(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 && len(args) != 3 && len(args) != 4 {
		return fmt.Errorf("use audiobook-navigate PART_ID [position DURATION | chapter NUMBER] [--apply]")
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
	items := m.cachedMusic(loadLocalIndex(localIndexPath()))
	selected := slices.IndexFunc(items, func(item source.MediaItem) bool {
		return item.Kind == source.MediaAudiobook && mediaBookmarkItemKey(item) == args[0]
	})
	if selected < 0 {
		return fmt.Errorf("choose a part ID from audiobook-replacement list")
	}
	book := localBookGroup(items, items[selected])
	type chapterTarget struct {
		part     int
		position time.Duration
	}
	var chapters []chapterTarget
	for i, item := range book.Items {
		fmt.Fprintf(out, "Part %d · %q · %s\n", i+1, item.Ref.ID, item.Duration)
		if path, err := m.localPlaybackPath(item); err == nil {
			entries, _ := readLocalAudiobookChapters(path)
			for _, chapter := range entries {
				if item.Duration > 0 && chapter.Start >= item.Duration {
					continue
				}
				chapters = append(chapters, chapterTarget{i, chapter.Start})
				fmt.Fprintf(out, "  Chapter %d · %s · %q\n", len(chapters), chapter.Start, chapter.Title)
			}
		}
	}
	if len(args) == 1 {
		return nil
	}
	var index int
	var offset time.Duration
	switch args[1] {
	case "position":
		at, err := time.ParseDuration(args[2])
		if err != nil {
			return fmt.Errorf("use a book position such as 40m10s")
		}
		index, offset, err = locateAudiobookOffset(book.Items, at)
		if err != nil {
			return err
		}
	case "chapter":
		i, err := strconv.Atoi(args[2])
		if err != nil || i < 1 || i > len(chapters) {
			return fmt.Errorf("select a listed sidecar chapter")
		}
		index, offset = chapters[i-1].part, chapters[i-1].position
	default:
		return fmt.Errorf("choose position or chapter")
	}
	item := book.Items[index]
	fmt.Fprintf(out, "Resume %q at part %d · %s within the part.\n", book.Title, index+1, offset)
	if len(args) == 3 {
		return nil
	}
	if args[3] != "--apply" {
		return fmt.Errorf("use --apply to review saving the resume position")
	}
	progressPath, positions, err := openMediaProgress()
	if err != nil {
		return err
	}
	bookPath, err := bookProgressPath()
	if err != nil {
		return err
	}
	progress, err := readAudiobookPartProgress(bookPath)
	if err != nil {
		return err
	}
	if positions == nil {
		positions = make(map[string]time.Duration)
	}
	before := make(map[string][]byte)
	names := []string{bookPath, progressPath}
	for _, path := range names {
		data, err := os.ReadFile(path)
		if err == nil {
			before[path] = data
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	// Re-read the same data before committing under both state locks.
	pb, err := readMediaProgress(progressPath)
	if err != nil {
		return err
	}
	bb, err := readAudiobookPartProgress(bookPath)
	if err != nil {
		return err
	}
	if !maps.Equal(pb, positions) || !reflect.DeepEqual(bb, progress) {
		return errStateChanged
	}
	positionKey := progressKey(item)
	if offset > 0 {
		positions[positionKey] = offset
	} else {
		delete(positions, positionKey)
	}
	entry := progress[book.Key]
	entry.Checkpoint = item.Ref.ID
	progress[book.Key] = entry
	bookData, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	positionData, err := json.Marshal(positions)
	if err != nil {
		return err
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	slices.Sort(names)
	return withRecoveryLocks("", names, func() error {
		for _, path := range names {
			current, err := os.ReadFile(path)
			if (err != nil && !os.IsNotExist(err)) || !bytes.Equal(current, before[path]) {
				return errStateChanged
			}
		}
		return applyRecoveryFiles("", names, before, map[string][]byte{bookPath: bookData, progressPath: positionData}, restoreRecoveryBytes)
	})
}
