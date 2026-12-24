package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type portableNote struct {
	ID, Artist, Title string
	Note              metadata.TrackNote
}

func personalNotes() ([]portableNote, error) {
	probe, err := personalDJNotePath("00000000-0000-0000-0000-000000000000")
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(filepath.Dir(probe))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notes []portableNote
	for _, entry := range files {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !entry.Type().IsRegular() || !recordingIDPattern.MatchString(id) {
			continue
		}
		record, err := loadPersonalDJNoteRecord(id)
		if err != nil {
			return nil, err
		}
		if record.Text != "" {
			notes = append(notes, portableNote{ID: id, Artist: record.Artist, Title: record.Title, Note: record.TrackNote})
		}
	}
	return notes, nil
}

func exportCollections(state *portableState, m model) error {
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	queues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	for _, queue := range queues {
		kept := namedQueue{Name: queue.Name}
		for _, item := range queue.Items {
			if portable := portableItem(item); portable.Valid() {
				kept.Items = append(kept.Items, portable)
			}
		}
		if len(kept.Items) > 0 {
			state.NamedQueues = append(state.NamedQueues, kept)
		}
	}
	root, err := mediaBookmarksRoot()
	if err != nil {
		return err
	}
	moments, err := readSavedMoments(root, m.legacyMomentItems())
	if err != nil {
		return err
	}
	for _, moment := range moments {
		moment.Item = portableItem(moment.Item)
		if moment.Item.Valid() {
			state.Moments = append(state.Moments, moment)
		}
	}
	notes, err := personalNotes()
	if err != nil {
		return err
	}
	for _, entry := range notes {
		u, err := remote.URL(entry.Note.URL, nil)
		if err == nil && u.RawQuery == "" {
			state.PersonalNotes = append(state.PersonalNotes, entry)
		}
	}
	return nil
}

type collectionWrite struct {
	path string
	data any
}

func reviewCollections(state portableState, restore func(source.MediaItem) source.MediaItem, out io.Writer) ([]collectionWrite, error) {
	var writes []collectionWrite
	planned := make(map[string]bool)
	add := func(path, label string, data any) error {
		if planned[path] {
			fmt.Fprintf(out, "Skipped duplicate %s.\n", label)
			return nil
		}
		if _, err := os.Lstat(path); err == nil {
			fmt.Fprintf(out, "Kept existing %s.\n", label)
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		planned[path] = true
		writes = append(writes, collectionWrite{path: path, data: data})
		return nil
	}
	if len(state.NamedQueues)+len(state.Moments)+len(state.PersonalNotes) == 0 {
		return nil, nil
	}
	queueDir, err := queuePresetsDir()
	if err != nil {
		return nil, err
	}
	invalid := 0
	for _, queue := range state.NamedQueues {
		if !validQueueName(queue.Name) {
			invalid++
			continue
		}
		var items []source.MediaItem
		for _, item := range queue.Items {
			if restored := restore(item); restored.Valid() {
				items = append(items, restored)
			} else {
				invalid++
			}
		}
		if len(items) == 0 {
			continue
		}
		queue.Items = items
		if err := add(filepath.Join(queueDir, queue.filename()), fmt.Sprintf("queue %q", queue.Name), queue); err != nil {
			return nil, err
		}
	}
	momentIndex := make(map[string][]mediaBookmark)
	for _, moment := range state.Moments {
		moment.Item = restore(moment.Item)
		if !moment.Item.Valid() || !isSpokenWord(moment.Item) || moment.Position < 0 || !validQueueName(moment.Name) {
			invalid++
			continue
		}
		dir, err := mediaBookmarksDir(moment.Item)
		if err != nil {
			return nil, err
		}
		existing, loaded := momentIndex[dir]
		if !loaded {
			existing, err = readMediaBookmarks(dir)
			if err != nil {
				return nil, err
			}
			momentIndex[dir] = existing
		}
		if slices.ContainsFunc(existing, func(old mediaBookmark) bool {
			return old.Name == moment.Name && old.Position == moment.Position
		}) {
			fmt.Fprintf(out, "Kept existing moment %q at %s.\n", moment.Name, moment.Position)
			continue
		}
		data, err := json.Marshal(moment)
		if err != nil || len(data) >= bookmarkRecordLimit {
			invalid++
			continue
		}
		key := fmt.Sprintf("%x.json", sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s", moment.Position, moment.Name))))
		if err := add(filepath.Join(dir, key), fmt.Sprintf("moment %q", moment.Name), moment); err != nil {
			return nil, err
		}
	}
	for _, entry := range state.PersonalNotes {
		u, err := remote.URL(entry.Note.URL, nil)
		if err != nil || u.RawQuery != "" || !validPersonalNoteText(entry.Note.Text) || !recordingIDPattern.MatchString(entry.ID) {
			invalid++
			continue
		}
		path, err := personalDJNotePath(entry.ID)
		if err != nil {
			return nil, err
		}
		entry.Note.Source, entry.Note.URL = "Personal DJ Note · "+u.Hostname(), u.String()
		if err := add(path, "DJ Note for "+entry.ID, personalNoteRecord{TrackNote: entry.Note, Artist: cleanStationName(entry.Artist), Title: cleanStationName(entry.Title)}); err != nil {
			return nil, err
		}
	}
	fmt.Fprintf(out, "Add %d named queues, moments, and personal notes in total. Skipped %d invalid or unavailable entries.\n", len(writes), invalid)
	return writes, nil
}
