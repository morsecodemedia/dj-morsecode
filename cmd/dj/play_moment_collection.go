package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type momentCollectionCheckpoint struct {
	IDs  []string
	Next int
}

func playMomentCollection(name string, restart bool, out io.Writer) error {
	dir, err := savedMomentCollectionsDir()
	if err != nil {
		return err
	}
	sets, err := readSavedMomentCollections(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(sets, func(c savedMomentCollection) bool { return strings.EqualFold(c.Name, name) })
	if i < 0 {
		return fmt.Errorf("saved moment collection is unavailable")
	}
	collection := sets[i]
	root, err := mediaBookmarksRoot()
	if err != nil {
		return err
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	_, feeds, _ := openEpisodeCache()
	m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots, EpisodeCache: feeds, ObservationHistory: observation.OpenUserListeningSink()}
	moments, err := readSavedMoments(root, m.legacyMomentItems())
	if err != nil {
		return err
	}
	type passage struct {
		mark mediaBookmark
		path string
	}
	var passages []passage
	for _, id := range collection.Moments {
		pos := slices.IndexFunc(moments, func(mark mediaBookmark) bool { return savedMomentCollectionID(mark) == id })
		if pos < 0 {
			fmt.Fprintf(out, "%s · unavailable moment\n", id)
			continue
		}
		mark := moments[pos]
		path, _ := localPodcastEpisode(mark.Item)
		if mark.Item.Ref.Source.Kind == source.KindLocal {
			path, _ = m.localPlaybackPath(mark.Item)
		}
		if path == "" || mark.End <= mark.Position {
			fmt.Fprintf(out, "%q · needs a local download and an excerpt range\n", mark.Name)
			continue
		}
		passages = append(passages, passage{mark, path})
	}
	if len(passages) != len(collection.Moments) {
		return fmt.Errorf("resolve unavailable passages before playing")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	checkpoint := filepath.Join(dir, ".play-"+collection.filename())
	return tryStateLock(checkpoint, func() error {
		current, err := readOptionalJSON[momentCollectionCheckpoint](checkpoint)
		if err != nil {
			return err
		}
		if restart || !slices.Equal(current.IDs, collection.Moments) {
			current = momentCollectionCheckpoint{IDs: collection.Moments}
		}
		if current.Next < 0 || current.Next > len(passages) {
			return fmt.Errorf("invalid collection checkpoint")
		}
		if current.Next == len(passages) {
			_, err := fmt.Fprintln(out, "Collection complete. Use --restart to play it again.")
			return err
		}
		for i, p := range passages[current.Next:] {
			position := current.Next + i
			fmt.Fprintf(out, "%d/%d · %q\n", position+1, len(passages), p.mark.Name)
			command := exec.CommandContext(ctx, "mpv", "--no-config", "--no-video", "--no-terminal", fmt.Sprintf("--start=%.6f", p.mark.Position.Seconds()), fmt.Sprintf("--end=%.6f", p.mark.End.Seconds()), "--", p.path)
			if err := command.Run(); err != nil {
				return err
			}
			if err := saveStateJSON(checkpoint, momentCollectionCheckpoint{IDs: collection.Moments, Next: position + 1}); err != nil {
				return err
			}
		}
		return nil
	})
}
