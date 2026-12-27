package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const offlineMetadataLimit = 3 << 20

type offlineEpisodeMetadata struct {
	Transcript        podcast.Transcript
	TranscriptVersion int
	Chapters          []podcast.Chapter
}

func readOfflineEpisodeMetadata(item source.MediaItem) offlineEpisodeMetadata {
	path, _ := localPodcastEpisode(item)
	if path == "" {
		return offlineEpisodeMetadata{}
	}
	file, err := os.Open(path + ".publisher.json")
	if err != nil {
		return offlineEpisodeMetadata{}
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, offlineMetadataLimit)
	if err != nil {
		return offlineEpisodeMetadata{}
	}
	var result offlineEpisodeMetadata
	if json.Unmarshal(data, &result) != nil {
		return offlineEpisodeMetadata{}
	}
	return result
}

func saveOfflineEpisodeMetadata(ctx context.Context, item source.MediaItem) {
	if item.TranscriptURL == "" && item.ChaptersURL == "" {
		return
	}
	path, _ := localPodcastEpisode(item)
	if path == "" {
		return
	}
	prior := readOfflineEpisodeMetadata(item)
	if (item.TranscriptURL == "" || len(prior.Transcript.Cues) > 0) && (item.ChaptersURL == "" || len(prior.Chapters) > 0) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if item.TranscriptURL != "" && len(prior.Transcript.Cues) == 0 {
		if transcript, version, err := podcast.ReadTranscriptVersion(ctx, item, 0); err == nil {
			prior.Transcript, prior.TranscriptVersion = transcript, version
		}
	}
	if item.ChaptersURL != "" && len(prior.Chapters) == 0 {
		if chapters, err := podcast.ReadChapters(ctx, item.ChaptersURL, item.Ref.Source.URI); err == nil {
			prior.Chapters = chapters
		}
	}
	if len(prior.Transcript.Cues) == 0 && len(prior.Chapters) == 0 {
		return
	}
	_ = withFileLock(filepath.Join(filepath.Dir(path), ".budget-lock"), func() error {
		if current, _ := localPodcastEpisode(item); current != path {
			return nil
		}
		existing := readOfflineEpisodeMetadata(item)
		if len(existing.Transcript.Cues) > 0 {
			prior.Transcript, prior.TranscriptVersion = existing.Transcript, existing.TranscriptVersion
		}
		if len(existing.Chapters) > 0 {
			prior.Chapters = existing.Chapters
		}
		return writeOfflineEpisodeMetadata(path, prior)
	})
}

func storeRefreshedTranscript(item source.MediaItem, path string, prior offlineEpisodeMetadata, transcript podcast.Transcript, version int) error {
	return withFileLock(filepath.Join(filepath.Dir(path), ".budget-lock"), func() error {
		if current, _ := localPodcastEpisode(item); current != path {
			return errors.New("episode download changed during transcript refresh")
		}
		existing := readOfflineEpisodeMetadata(item)
		if existing.TranscriptVersion != prior.TranscriptVersion || !reflect.DeepEqual(existing.Transcript, prior.Transcript) {
			return errors.New("transcript changed during refresh; retry")
		}
		existing.Transcript, existing.TranscriptVersion = transcript, version
		return writeOfflineEpisodeMetadata(path, existing)
	})
}

func writeOfflineEpisodeMetadata(path string, value offlineEpisodeMetadata) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > offlineMetadataLimit {
		return errors.New("publisher metadata exceeds the offline limit")
	}
	sidecar := path + ".publisher.json"
	usage, err := offlineDiskUsage(filepath.Dir(path))
	if err != nil {
		return err
	}
	if info, err := os.Stat(sidecar); err == nil {
		usage -= info.Size()
	}
	if usage+int64(len(data))+1 > podcastBudget() {
		return errors.New("offline podcast storage limit reached")
	}
	return saveStateJSON(sidecar, value)
}
