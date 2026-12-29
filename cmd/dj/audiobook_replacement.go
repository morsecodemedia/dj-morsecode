package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func audiobookReplacement(args []string, in io.Reader, out io.Writer) error {
	list := len(args) == 1 && args[0] == "list"
	apply := len(args) == 3 && args[2] == "--apply"
	if len(args) != 2 && !apply && !list {
		return fmt.Errorf("use dj audiobook-replacement list or dj audiobook-replacement OLD_ID NEW_ID [--apply]")
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	m := model{MusicRoots: roots, MusicDirectory: configuredMusicDirectory(), ObservationHistory: observation.OpenUserListeningSink()}
	known := m.cachedMusic(loadLocalIndex(localIndexPath()))
	replacements := known
	for _, entry := range m.listeningEntries() {
		if entry.Kind == history.KindMedia && entry.Media.Kind == source.MediaAudiobook {
			known = append(known, entry.Media)
		}
	}
	if list {
		known = slices.Clone(known)
		slices.SortFunc(known, func(a, b source.MediaItem) int {
			if order := strings.Compare(a.Ref.ID, b.Ref.ID); order != 0 {
				return order
			}
			return strings.Compare(a.Ref.Source.ID, b.Ref.Source.ID)
		})
		seen := make(map[string]bool)
		for _, item := range known {
			if item.Kind != source.MediaAudiobook || item.Ref.Source.Kind != source.KindLocal {
				continue
			}
			id := mediaBookmarkItemKey(item)
			if seen[id] {
				continue
			}
			seen[id] = true
			fmt.Fprintf(out, "%s · %q · %s\n", id, item.Ref.ID, item.Duration)
		}
		return nil
	}

	oldIndex := slices.IndexFunc(known, func(item source.MediaItem) bool {
		return item.Kind == source.MediaAudiobook && mediaBookmarkItemKey(item) == args[0]
	})
	nextIndex := slices.IndexFunc(replacements, func(item source.MediaItem) bool {
		return item.Kind == source.MediaAudiobook && mediaBookmarkItemKey(item) == args[1]
	})
	if oldIndex < 0 || nextIndex < 0 || args[0] == args[1] {
		return fmt.Errorf("choose two distinct local audiobook part IDs")
	}
	old, next := known[oldIndex], replacements[nextIndex]
	if old.Duration <= 0 || next.Duration <= 0 || (old.Duration-next.Duration).Abs() > 2*time.Second {
		return fmt.Errorf("part durations do not establish a safe mapping")
	}
	nextPath, err := m.localPlaybackPath(next)
	if err != nil {
		return err
	}
	oldPath, err := m.localPlaybackPath(old)
	if err != nil {
		root := roots[old.Ref.Source.ID]
		if root == "" && old.Ref.Source.ID == "" {
			root = m.MusicDirectory
		}
		local, valid := filepath.Localize(old.Ref.ID)
		if root == "" || valid != nil {
			return fmt.Errorf("old chapter sidecar location is unavailable")
		}
		oldPath = filepath.Join(root, local)
	}
	a, err := readLocalAudiobookChapters(oldPath)
	if err != nil {
		return err
	}
	b, err := readLocalAudiobookChapters(nextPath)
	if err != nil {
		return err
	}
	if len(a) == 0 || len(a) != len(b) {
		return fmt.Errorf("matching chapter sidecars are required")
	}
	for i, ch := range a {
		if !strings.EqualFold(ch.Title, b[i].Title) || (ch.Start-b[i].Start).Abs() > time.Second {
			return fmt.Errorf("chapter %d differs across the two parts", i+1)
		}
	}
	progress, positions, err := openMediaProgress()
	if err != nil {
		return err
	}
	oldKey, nextKey := progressKey(old), progressKey(next)
	at := positions[oldKey]
	oldDir, err := mediaBookmarksDir(old)
	if err != nil {
		return err
	}
	nextDir, err := mediaBookmarksDir(next)
	if err != nil {
		return err
	}
	marks, err := readMediaBookmarks(oldDir)
	if err != nil {
		return err
	}
	if at < 0 || at >= next.Duration || slices.ContainsFunc(marks, func(mark mediaBookmark) bool { return mark.Position >= next.Duration || mark.End > next.Duration }) {
		return fmt.Errorf("recorded positions exceed the replacement duration")
	}
	fmt.Fprintf(out, "%q → %q · %d matching chapters · resume at %s · %d moments\n", old.Ref.ID, next.Ref.ID, len(a), at, len(marks))
	if !apply {
		return nil
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(progress, func() error {
		current, err := readMediaProgress(progress)
		if err != nil {
			return err
		}
		latest, err := readMediaBookmarks(oldDir)
		if err != nil {
			return err
		}
		if current[oldKey] != at || current[nextKey] != positions[nextKey] || !reflect.DeepEqual(latest, marks) {
			return errStateChanged
		}
		if existing := current[nextKey]; existing > 0 && existing != at {
			return fmt.Errorf("replacement already has a different resume position")
		}
		// Deterministic filenames make a retry safe after an interrupted copy.
		for _, mark := range marks {
			target := filepath.Join(nextDir, fmt.Sprintf("replacement-%x.json", sha256.Sum256([]byte(oldKey+"\x00"+mark.File))))
			mark.Item = next
			if existing, e := readOptionalJSON[mediaBookmark](target); e != nil {
				return e
			} else if existing.Name != "" {
				mark.File = ""
				if !reflect.DeepEqual(existing, mark) {
					return errStateChanged
				}
				continue
			}
			if err := writeStateJSON(target, mark, false); err != nil && !os.IsExist(err) {
				return err
			}
		}
		if at > 0 {
			if current == nil {
				current = make(map[string]time.Duration)
			}
			current[nextKey] = at
			return saveStateJSON(progress, current)
		}
		return nil
	})
}
