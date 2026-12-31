package main

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type audiobookPassage struct {
	PartID     string
	Start, End time.Duration
}

func resolveAudiobookPassage(mark audiobookPassage) ([]localPassage, []string, error) {
	roots, err := configuredLocalLibraries()
	if err != nil {
		return nil, nil, err
	}
	m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
	items := m.cachedMusic(loadLocalIndex(localIndexPath()))
	index := slices.IndexFunc(items, func(item source.MediaItem) bool {
		return item.Kind == source.MediaAudiobook && mediaBookmarkItemKey(item) == mark.PartID
	})
	if index < 0 {
		return nil, nil, fmt.Errorf("choose an indexed audiobook part ID")
	}
	book := localBookGroup(items, items[index])
	if mark.Start < 0 || mark.End <= mark.Start {
		return nil, nil, fmt.Errorf("choose an increasing book passage")
	}
	var passages []localPassage
	var ids []string
	var elapsed time.Duration
	for _, item := range book.Items {
		if item.Duration <= 0 || elapsed > 30*24*time.Hour {
			return nil, nil, fmt.Errorf("passage requires indexed part durations")
		}
		boundary := elapsed + item.Duration
		if start, end := max(elapsed, mark.Start), min(boundary, mark.End); end > start {
			path, err := m.localPlaybackPath(item)
			if err != nil {
				return nil, nil, err
			}
			passage := mediaBookmark{Name: item.Ref.ID, Position: start - elapsed, End: end - elapsed, Item: item}
			passages = append(passages, localPassage{passage, path})
			ids = append(ids, fmt.Sprintf("%s@%d-%d", mediaBookmarkItemKey(item), passage.Position, passage.End))
		}
		elapsed = boundary
		if elapsed >= mark.End {
			return passages, ids, nil
		}
	}
	return nil, nil, fmt.Errorf("passage extends past the end of the book")
}

func audiobookPassageCLI(args []string, in io.Reader, out io.Writer) error {
	path, err := appConfigPath("audiobook-passages.json")
	if err != nil {
		return err
	}
	marks, err := readOptionalJSON[map[string]audiobookPassage](path)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		var names []string
		for name := range marks {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			mark := marks[name]
			fmt.Fprintf(out, "%q · %s–%s\n", name, mark.Start, mark.End)
		}
		return nil
	}
	if len(args) < 2 || !validQueueName(args[1]) {
		return fmt.Errorf("use audiobook-passage save NAME PART_ID START END or play NAME [--restart]")
	}
	name := args[1]
	switch args[0] {
	case "save":
		if len(args) != 5 {
			return fmt.Errorf("provide a part ID and book-relative start and end")
		}
		start, e1 := time.ParseDuration(args[3])
		end, e2 := time.ParseDuration(args[4])
		if e1 != nil || e2 != nil {
			return fmt.Errorf("use offsets such as 10m30s and 1h")
		}
		mark := audiobookPassage{args[2], start, end}
		parts, _, err := resolveAudiobookPassage(mark)
		if err != nil {
			return err
		}
		for _, p := range parts {
			fmt.Fprintf(out, "%q · %s–%s\n", p.mark.Name, p.mark.Position, p.mark.End)
		}
		fmt.Fprintf(out, "Save reviewed passage %q?\n", name)
		ok, err := confirmTransfer(in, out)
		if err != nil || !ok {
			return err
		}
		if marks == nil {
			marks = make(map[string]audiobookPassage)
		}
		prior, known := marks[name]
		return withStateLock(path, func() error {
			current, err := readOptionalJSON[map[string]audiobookPassage](path)
			if err != nil {
				return err
			}
			value, exists := current[name]
			if exists != known || value != prior {
				return errStateChanged
			}
			if current == nil {
				current = make(map[string]audiobookPassage)
			}
			current[name] = mark
			return saveStateJSON(path, current)
		})
	case "play":
		if len(args) != 2 && (len(args) != 3 || args[2] != "--restart") {
			return fmt.Errorf("use audiobook-passage play NAME [--restart]")
		}
		mark, ok := marks[name]
		if !ok {
			return fmt.Errorf("unknown audiobook passage")
		}
		parts, ids, err := resolveAudiobookPassage(mark)
		if err != nil {
			return err
		}
		file := (namedQueue{Name: name}).filename()
		return runCheckpointedPassages(filepath.Join(filepath.Dir(path), ".audiobook-passage-"+file), ids, parts, len(args) == 3, out)
	default:
		return fmt.Errorf("choose save or play")
	}
}
