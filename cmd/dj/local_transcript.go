package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func localTranscriptPath(item source.MediaItem) (string, error) {
	return appConfigPath("local-transcripts/" + mediaBookmarkItemKey(item) + ".json")
}

func readLocalTranscript(item source.MediaItem) podcast.Transcript {
	if item.Ref.Source.Kind != source.KindPodcast || !item.Valid() {
		return podcast.Transcript{}
	}
	path, err := localTranscriptPath(item)
	if err != nil {
		return podcast.Transcript{}
	}
	transcript, _ := readOfflineAuditFile[podcast.Transcript](path, offlineMetadataLimit)
	return transcript
}

func importLocalTranscript(selector, path string, in io.Reader, out io.Writer) error {
	item, err := findLocalTranscriptEpisode(selector)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("choose a regular transcript file")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 1<<20)
	if err != nil {
		return err
	}
	transcript, err := podcast.ParseLocalTranscript(string(data), strings.ToLower(filepath.Ext(path)))
	if err != nil {
		return err
	}
	reportTranscriptComparison(out, readLocalTranscript(item), transcript)
	for _, cue := range transcript.Cues[:min(5, len(transcript.Cues))] {
		if transcript.Timed {
			fmt.Fprintf(out, "%s · ", cue.Start)
		}
		fmt.Fprintf(out, "%q\n", cue.Text)
	}
	target, err := localTranscriptPath(item)
	if err != nil {
		return err
	}
	before, err := readOptionalJSON[podcast.Transcript](target)
	if err != nil {
		return err
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return saveReviewedPreference(target, func() (podcast.Transcript, error) { return readOptionalJSON[podcast.Transcript](target) }, before, transcript)
}

func findLocalTranscriptEpisode(selector string) (source.MediaItem, error) {
	if strings.TrimSpace(selector) == "" {
		return source.MediaItem{}, fmt.Errorf("provide an episode title or ID")
	}
	items, err := downloadedEpisodes()
	if err != nil {
		return source.MediaItem{}, err
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return source.MediaItem{}, err
	}
	for _, feed := range feeds {
		items = append(items, feed.Episodes...)
	}
	var chosen source.MediaItem
	for _, item := range items {
		if mediaBookmarkItemKey(item) != selector && item.Ref.ID != selector && !strings.EqualFold(item.Title, selector) {
			continue
		}
		if chosen.Valid() && progressKey(chosen) != progressKey(item) {
			return source.MediaItem{}, errors.New("episode title matches more than one cached episode")
		}
		chosen = item
	}
	if !chosen.Valid() {
		return source.MediaItem{}, fmt.Errorf("episode is unavailable in the inbox and downloads")
	}
	return chosen, nil
}
