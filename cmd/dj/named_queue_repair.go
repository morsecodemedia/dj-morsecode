package main

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func repairNamedQueue(name string, in io.Reader, out io.Writer) error {
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	queues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(queues, func(q namedQueue) bool { return strings.EqualFold(q.Name, name) })
	if i < 0 {
		return fmt.Errorf("named queue is unavailable")
	}
	before := queues[i]
	next := namedQueue{Name: before.Name, Items: slices.Clone(before.Items)}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	m := model{MusicRoots: roots, MusicDirectory: configuredMusicDirectory()}
	copies := m.cachedMusic(loadLocalIndex(localIndexPath()))
	count := 0
	for position, item := range before.Items {
		if item.Ref.Source.Kind != source.KindLocal {
			continue
		}
		if _, err := m.configuredLocalPlaybackPath(item); err == nil {
			continue
		}
		matches := []source.MediaItem{}
		for _, copy := range copies {
			if item.Kind != copy.Kind {
				continue
			}
			strict := item.RecordingID != "" && item.RecordingID == copy.RecordingID
			tags := item.Artist != "" && item.Title != "" && item.Album != "" && strings.EqualFold(item.Artist, copy.Artist) && strings.EqualFold(item.Title, copy.Title) && strings.EqualFold(item.Album, copy.Album) && item.Duration > 0 && copy.Duration > 0 && (item.Duration-copy.Duration).Abs() <= 2*time.Second
			if !strict && !tags {
				continue
			}
			if _, err := m.configuredLocalPlaybackPath(copy); err == nil {
				matches = append(matches, copy)
			}
		}
		if existing, err := m.localPlaybackPath(item); err == nil {
			for _, copy := range copies {
				if address, e := m.configuredLocalPlaybackPath(copy); e == nil && address == existing {
					matches = []source.MediaItem{copy}
					break
				}
			}
		}
		if len(matches) != 1 {
			fmt.Fprintf(out, "Position %d · %q · %d verified alternatives\n", position+1, item.Title, len(matches))
			continue
		}
		replacement := matches[0]
		replacement.QueueGroup = item.QueueGroup
		next.Items[position] = replacement
		count++
		fmt.Fprintf(out, "Position %d · %q → %q\n", position+1, item.Ref.ID, replacement.Ref.ID)
	}
	fmt.Fprintf(out, "%d proposed substitutions\n", count)
	if count == 0 || in == nil {
		return nil
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	path := filepath.Join(dir, before.filename())
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[namedQueue](path)
		if err != nil {
			return err
		}
		if current.Name != before.Name || !slices.Equal(current.Items, before.Items) {
			return errStateChanged
		}
		if _, err := writeNamedQueueSnapshot(dir, before, time.Now()); err != nil {
			return err
		}
		return saveStateJSON(path, next)
	})
}
