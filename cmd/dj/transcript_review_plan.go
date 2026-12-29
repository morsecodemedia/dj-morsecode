package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"bufio"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type transcriptReviewPlan struct {
	Episode                    string
	Before, Next               podcast.Transcript
	BeforeVersion, NextVersion int
	Changes                    []transcriptCueChange
}

func planTranscriptReview(selector, destination string, out io.Writer) error {
	item, err := findTranscriptEpisode(selector)
	if err != nil {
		return err
	}
	prior := readOfflineEpisodeMetadata(item)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	next, version, err := podcast.ReadTranscriptVersion(ctx, item, 0)
	if err != nil {
		return fmt.Errorf("refresh publisher transcript: %s", safeDiagnostic(err.Error()))
	}
	plan := transcriptReviewPlan{mediaBookmarkItemKey(item), prior.Transcript, next, prior.TranscriptVersion, version, savedTranscriptCueChanges(item, prior.Transcript, next)}
	file, err := stateFile(destination)
	if err != nil {
		return err
	}
	if err := finishStateExport(file, json.NewEncoder(file).Encode(plan)); err != nil {
		return err
	}
	reportTranscriptComparison(out, plan.Before, plan.Next)
	_, err = fmt.Fprintln(out, "Saved private transcript review plan.")
	return err
}

func applyTranscriptReviewPlan(path string, in io.Reader, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 8<<20)
	if err != nil {
		return err
	}
	var plan transcriptReviewPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return err
	}
	item, err := findTranscriptEpisode(plan.Episode)
	if err != nil {
		return err
	}
	prior := readOfflineEpisodeMetadata(item)
	if prior.TranscriptVersion != plan.BeforeVersion || !reflect.DeepEqual(prior.Transcript, plan.Before) {
		return errStateChanged
	}
	changes := savedTranscriptCueChanges(item, plan.Before, plan.Next)
	// The edited file cannot supply a bookmark path. Rebuild changes from current state.
	for i := range changes {
		changes[i].Bookmark.File = ""
	}
	if !reflect.DeepEqual(changes, plan.Changes) {
		return errStateChanged
	}
	download, _ := localPodcastEpisode(item)
	return applyReviewedTranscript(item, download, prior, plan.Next, plan.NextVersion, in, out, true)
}

func showTranscriptCollection(name string, args []string, in io.Reader, out io.Writer) error {
	if !validQueueName(name) || len(args) == 0 {
		return fmt.Errorf("provide a collection name and search terms")
	}
	items, err := downloadedEpisodes()
	if err != nil {
		return err
	}
	var hits []transcriptSearchHit
	for _, item := range items {
		t := readOfflineEpisodeMetadata(item).Transcript
		show := false
		for i, cue := range t.Cues {
			if len(hits) >= 50 {
				break
			}
			if !matchesOfflineTranscriptTerms(args, item, cue) {
				continue
			}
			if !show {
				fmt.Fprintf(out, "%s · %q\n", mediaBookmarkItemKey(item), item.Title)
				show = true
			}
			if !t.Timed || cue.Untimed {
				fmt.Fprintf(out, "  untimed · %q\n", cue.Text)
				continue
			}
			end := t.CueEnd(i, item.Duration)
			if end <= cue.Start {
				continue
			}
			fmt.Fprintf(out, "  %d · %s–%s · %q\n", len(hits)+1, cue.Start, end, cue.Text)
			hits = append(hits, transcriptSearchHit{item, cue.Text, cue.Speaker, cue.Start, end, true})
		}
	}
	if len(hits) == 0 {
		return fmt.Errorf("no matching timed passages with usable ranges")
	}
	fmt.Fprintln(out, "Enter the passage numbers to save, separated by spaces.")
	scanner := bufio.NewScanner(in)
	if !scanner.Scan() {
		return scanner.Err()
	}
	return saveSelectedTranscriptHits(name, scanner.Text(), hits, out)
}

func saveSelectedTranscriptHits(name, selection string, hits []transcriptSearchHit, out io.Writer) error {
	dir, err := savedMomentCollectionsDir()
	if err != nil {
		return err
	}
	collection := savedMomentCollection{Name: name}
	var moments []mediaBookmark
	var made []string
	applied := false
	defer func() {
		if !applied {
			for _, file := range made {
				_ = os.Remove(file)
			}
		}
	}()
	indices, err := reviewedQueueNumbers(selection, len(hits))
	if err != nil {
		return err
	}
	for _, i := range indices {
		hit := hits[i-1]
		mark, err := writeTranscriptMoment(hit, true)
		if err != nil {
			return err
		}
		folder, err := mediaBookmarksDir(hit.Episode)
		if err != nil {
			return err
		}
		made = append(made, filepath.Join(folder, mark.File))
		moments = append(moments, mark)
		collection.Moments = append(collection.Moments, savedMomentCollectionID(mark))
	}
	err = withStateLock(filepath.Join(dir, collection.filename()), func() error {
		if _, err := os.Stat(filepath.Join(dir, collection.filename())); !os.IsNotExist(err) {
			return fmt.Errorf("choose a new collection name")
		}
		return saveSavedMomentCollection(dir, collection, moments)
	})
	if err != nil {
		return err
	}
	applied = true
	_, err = fmt.Fprintf(out, "Saved %d passages in %q.\n", len(moments), name)
	return err
}
