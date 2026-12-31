package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type cachedPublisherTranscript struct {
	Data      podcast.Transcript
	Version   int
	Enclosure [32]byte
	Fetched   time.Time
}

type publisherTranscriptAlignment struct {
	Enclosure, Transcript [32]byte
	Offset                time.Duration
	Segments              []transcriptAlignmentSegment `json:",omitempty"`
}

func transcriptCachePath(item source.MediaItem) (string, error) {
	return appConfigPath(filepath.Join("publisher-transcripts", fmt.Sprintf("%x.json", sha256.Sum256([]byte(progressKey(item))))))
}

func cachedTranscript(item source.MediaItem) cachedPublisherTranscript {
	path, err := transcriptCachePath(item)
	if err != nil {
		return cachedPublisherTranscript{}
	}
	entry, _ := readOfflineAuditFile[cachedPublisherTranscript](path, offlineMetadataLimit)
	return entry
}

func enclosureIdentity(item source.MediaItem) [32]byte {
	return sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d", item.Ref.URI, item.Duration, item.EnclosureBytes)))
}

func transcriptIdentity(t podcast.Transcript) [32]byte {
	data, _ := json.Marshal(t)
	return sha256.Sum256(data)
}

func editionWarning(item source.MediaItem, t podcast.Transcript, enclosure [32]byte) string {
	if enclosure != ([32]byte{}) && enclosure != enclosureIdentity(item) {
		return "Episode enclosure or duration changed since the transcript was cached."
	}
	if t.Timed && item.Duration > 0 {
		for _, cue := range t.Cues {
			if !cue.Untimed && max(cue.Start, cue.End) > item.Duration+5*time.Second {
				return "Transcript timestamps exceed the published audio duration."
			}
		}
	}
	return ""
}

func reviewedTranscript(item source.MediaItem, t podcast.Transcript, enclosure [32]byte) (podcast.Transcript, string) {
	warning := editionWarning(item, t, enclosure)
	path, err := transcriptCachePath(item)
	if err == nil && t.Timed {
		review, _ := readOptionalJSON[publisherTranscriptAlignment](path + ".alignment")
		if review.Enclosure == enclosureIdentity(item) && review.Transcript == transcriptIdentity(t) &&
			review.Offset >= -30*time.Minute && review.Offset <= 30*time.Minute {
			if len(review.Segments) > 0 {
				if aligned, err := applyTranscriptSegments(t, review.Offset, review.Segments); err == nil &&
					editionWarning(item, aligned, enclosureIdentity(item)) == "" {
					return aligned, "Using listener-reviewed piecewise transcript alignment."
				}
				t.Timed = false
				return t, "Saved piecewise transcript alignment is invalid for this edition."
			}
			t.Cues = slices.Clone(t.Cues)
			for i, cue := range t.Cues {
				if !cue.Untimed {
					t.Cues[i].Start = max(0, cue.Start+review.Offset)
					if cue.End > 0 {
						t.Cues[i].End = max(0, cue.End+review.Offset)
					}
				}
			}
			return t, "Using listener-reviewed transcript alignment."
		}
	}
	if warning != "" {
		t.Timed = false
	}
	return t, warning
}

func cachedFeedEpisodes(feedURL string) ([]source.MediaItem, error) {
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return nil, err
	}
	feed, exists := feeds[feedURL]
	if !exists {
		return nil, fmt.Errorf("open or refresh this podcast feed before selecting episodes")
	}
	return feed.Episodes, nil
}

func cachePublisherTranscripts(ctx context.Context, args []string, out io.Writer) error {
	if len(args) < 1 || len(args) > 11 {
		return fmt.Errorf("use transcript-cache FEED_URL [EPISODE_ID...] (up to 10)")
	}
	episodes, err := cachedFeedEpisodes(args[0])
	if err != nil {
		return err
	}
	if len(args) == 1 {
		for _, item := range episodes {
			status := "publisher transcript available"
			if len(cachedTranscript(item).Data.Cues) > 0 {
				status = "cached"
			} else if len(podcast.TranscriptVersions(item)) == 0 {
				status = "no publisher transcript"
			}
			fmt.Fprintf(out, "%q · %q · %s\n", item.Ref.ID, item.Title, status)
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var failed int
	seen := make(map[string]bool)
	for _, id := range args[1:] {
		if seen[id] {
			continue
		}
		seen[id] = true
		i := slices.IndexFunc(episodes, func(item source.MediaItem) bool { return item.Ref.ID == id })
		if i < 0 {
			fmt.Fprintf(out, "%q · episode unavailable\n", id)
			failed++
			continue
		}
		item := episodes[i]
		if err := fetchPublisherTranscript(ctx, item); err != nil {
			fmt.Fprintf(out, "%q · %s\n", item.Title, err)
			failed++
			continue
		}
		fmt.Fprintf(out, "%q · cached transcript\n", item.Title)
	}
	if failed > 0 {
		return fmt.Errorf("%d transcript fetches did not complete", failed)
	}
	return nil
}

func fetchPublisherTranscript(ctx context.Context, item source.MediaItem) error {
	if len(podcast.TranscriptVersions(item)) == 0 {
		return fmt.Errorf("no publisher transcript")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	t, ver, err := podcast.ReadTranscriptVersion(ctx, item, 0)
	if err != nil {
		return fmt.Errorf("publisher transcript unavailable")
	}
	path, err := transcriptCachePath(item)
	if err != nil {
		return err
	}
	entry := cachedPublisherTranscript{t, ver, enclosureIdentity(item), time.Now().UTC()}
	payload, err := json.Marshal(entry)
	if err != nil || len(payload) > offlineMetadataLimit {
		return fmt.Errorf("publisher transcript exceeds the cache limit")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return withStateLock(filepath.Join(dir, "index"), func() error {
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var count int
		for _, file := range files {
			if strings.HasSuffix(file.Name(), ".json") {
				count++
			}
		}
		if _, err := os.Lstat(path); os.IsNotExist(err) && count >= 100 {
			return fmt.Errorf("publisher transcript cache has reached 100 episodes")
		}
		return saveStateJSON(path, entry)
	})
}

func reviewTranscriptEdition(args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 || len(args) > 3+maxTranscriptAlignmentSegments {
		return fmt.Errorf("use transcript-edition FEED_URL EPISODE_ID [OFFSET_SECONDS [START=OFFSET ...]]")
	}
	items, err := cachedFeedEpisodes(args[0])
	if err != nil {
		return err
	}
	i := slices.IndexFunc(items, func(item source.MediaItem) bool { return item.Ref.ID == args[1] })
	if i < 0 {
		return fmt.Errorf("unknown cached episode")
	}
	item := items[i]
	data, enclosure := transcriptEditionForReview(item)
	if len(data.Cues) == 0 {
		return fmt.Errorf("cache a publisher transcript first")
	}
	_, status := reviewedTranscript(item, data, enclosure)
	if status == "" {
		status = "No enclosure mismatch or duration overrun detected. Dynamic ad edits may still shift timing."
	}
	fmt.Fprintln(out, status)
	if len(args) == 2 {
		return nil
	}
	seconds, err := strconv.Atoi(args[2])
	if err != nil || seconds < -1800 || seconds > 1800 || !data.Timed {
		return fmt.Errorf("choose a signed offset in seconds within 30 minutes for a timed transcript")
	}
	review := publisherTranscriptAlignment{
		Enclosure: enclosureIdentity(item), Transcript: transcriptIdentity(data),
		Offset: time.Duration(seconds) * time.Second,
	}
	if len(args) > 3 {
		review.Segments, err = parseTranscriptAlignmentSegments(args[3:])
		if err != nil {
			return err
		}
		aligned, err := applyTranscriptSegments(data, review.Offset, review.Segments)
		if err != nil {
			return err
		}
		if warning := editionWarning(item, aligned, review.Enclosure); warning != "" {
			return fmt.Errorf("%s", warning)
		}
		fmt.Fprintf(out, "From 0s, apply an offset of %s.\n", review.Offset)
		for _, segment := range review.Segments {
			fmt.Fprintf(out, "From publisher time %s, apply an offset of %s.\n", segment.Start, segment.Offset)
		}
		fmt.Fprintln(out, "Have you verified these offsets against this audio edition?")
	} else {
		fmt.Fprintf(out, "Apply your verified %+d second offset to this audio edition?\n", seconds)
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	path, err := transcriptCachePath(item)
	if err != nil {
		return err
	}
	return withStateLock(path+".alignment", func() error {
		current, currentEnclosure := transcriptEditionForReview(item)
		if currentEnclosure != enclosure || transcriptIdentity(current) != review.Transcript {
			return errStateChanged
		}
		return saveStateJSON(path+".alignment", review)
	})
}

func transcriptEditionForReview(item source.MediaItem) (podcast.Transcript, [32]byte) {
	meta := readOfflineEpisodeMetadata(item)
	if len(meta.Transcript.Cues) > 0 {
		return meta.Transcript, meta.TranscriptEnclosure
	}
	cached := cachedTranscript(item)
	return cached.Data, cached.Enclosure
}
