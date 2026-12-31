package main

import (
	"context"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type localPassage struct {
	mark mediaBookmark
	path string
}

type momentCollectionCheckpoint struct {
	IDs            []string
	Next           int
	Position       time.Duration `json:",omitempty"`
	Source         string        `json:",omitempty"`
	Start, End     time.Duration
	SourceSize     int64     `json:",omitempty"`
	SourceModified time.Time `json:",omitzero"`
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
	var passages []localPassage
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
		passages = append(passages, localPassage{mark, path})
	}
	if len(passages) != len(collection.Moments) {
		return fmt.Errorf("resolve unavailable passages before playing")
	}
	checkpoint := filepath.Join(dir, ".play-"+collection.filename())
	return runCheckpointedPassages(checkpoint, collection.Moments, passages, restart, out)
}

func runCheckpointedPassages(checkpoint string, ids []string, passages []localPassage, restart bool, out io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	return tryStateLock(checkpoint, func() error {
		current, err := readOptionalJSON[momentCollectionCheckpoint](checkpoint)
		if err != nil {
			return err
		}
		if restart || !slices.Equal(current.IDs, ids) {
			current = momentCollectionCheckpoint{IDs: ids}
		}
		if current.Next < 0 || current.Next > len(passages) {
			return fmt.Errorf("invalid collection checkpoint")
		}
		if current.Next == len(passages) {
			_, err := fmt.Fprintln(out, "Collection complete. Use --restart to play it again.")
			return err
		}
		scratch, err := os.MkdirTemp("", "dj-passage-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(scratch)
		socket := filepath.Join(scratch, "ipc")
		proc := mpv.NewProcess(socket)
		if err := proc.Start(); err != nil {
			return err
		}
		defer proc.Stop()
		if err := proc.WaitReady(); err != nil {
			return err
		}
		client, err := player.New(socket)
		if err != nil {
			return err
		}
		defer client.Close()
		for i, p := range passages[current.Next:] {
			position := current.Next + i
			fmt.Fprintf(out, "%d/%d · %q\n", position+1, len(passages), p.mark.Name)
			info, err := os.Stat(p.path)
			if err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("passage source is unavailable")
			}

			start := p.mark.Position
			if i == 0 && current.Source == p.path && current.SourceSize == info.Size() && current.SourceModified.Equal(info.ModTime()) && current.Start == start && current.End == p.mark.End && current.Position >= start && current.Position < p.mark.End {
				start = current.Position
			}
			state := momentCollectionCheckpoint{IDs: ids, Next: position, Position: start, Source: p.path, SourceSize: info.Size(), SourceModified: info.ModTime(), Start: p.mark.Position, End: p.mark.End}
			if err := playCheckpointedPassage(ctx, client, p.path, start, p.mark.End, func(at time.Duration) error {
				state.Position = at
				return saveStateJSON(checkpoint, state)
			}); err != nil {
				return err
			}
			if err := saveStateJSON(checkpoint, momentCollectionCheckpoint{IDs: ids, Next: position + 1}); err != nil {
				return err
			}
		}

		return nil
	})
}

func playCheckpointedPassage(ctx context.Context, client *player.Player, path string, start, end time.Duration, save func(time.Duration) error) error {
	if err := client.SetPaused(true); err != nil {
		return err
	}
	entry, err := client.Load(path)
	if err != nil {
		return err
	}
	if err := save(start); err != nil {
		return err
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.Now().Add(6 * time.Second)
	ready := false
	last := start
	lastSample := time.Now()
	for {
		select {
		case <-ctx.Done():
			if err := save(last); err != nil {
				return err
			}
			return ctx.Err()
		case <-ticker.C:
			s := snapshotPlayback(client)
			if !ready {
				if s.Valid && s.RootID == entry && s.Duration > 0 {
					if end > s.Duration+time.Second {
						return fmt.Errorf("excerpt extends beyond available recording")
					}
					if err := client.Seek(start, true); err != nil {
						return err
					}
					if err := client.SetPaused(false); err != nil {
						return err
					}
					ready = true
				} else if time.Now().After(deadline) {
					return fmt.Errorf("passage playback did not start")
				}
				continue
			}
			if s.MediaEnd.RootID == entry && s.MediaEnd.Reason == "eof" && end-last < time.Second {
				return nil
			}
			if s.Valid && s.RootID != entry {
				return fmt.Errorf("passage playback ended early")
			}
			if !s.Valid {
				if time.Since(lastSample) > 6*time.Second {
					return fmt.Errorf("lost the passage playback connection")
				}
				continue
			}
			lastSample = time.Now()
			if s.Position >= end {
				return client.SetPaused(true)
			}
			if s.Position > last {
				last = s.Position
				if err := save(last); err != nil {
					return err
				}
			}
		}
	}
}
