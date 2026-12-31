package main

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestReviewedPiecewiseTranscriptEdition(t *testing.T) {
	setStationImportConfig(t)
	const feed = "https://example.test/feed"
	item := source.MediaItem{
		Kind: source.MediaEpisode, Duration: time.Minute,
		Ref: source.ItemRef{ID: "episode", URI: "https://example.test/edition.ogg",
			Source: source.Source{Kind: source.KindPodcast, URI: feed}},
	}
	path, _, err := openEpisodeCache()
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, map[string]podcast.Feed{feed: {Episodes: []source.MediaItem{item}}}); err != nil {
		t.Fatal(err)
	}
	path, err = transcriptCachePath(item)
	if err != nil {
		t.Fatal(err)
	}
	untimed := podcast.Cue{Text: "Studio notes", Speaker: "Producer", Untimed: true}
	data := podcast.Transcript{Timed: true, Cues: []podcast.Cue{
		{Start: time.Second, End: 3 * time.Second, Text: "Welcome", Speaker: "Host"},
		untimed,
		{Start: 20 * time.Second, End: 24 * time.Second, Text: "We're back", Speaker: "Host"},
	}}
	enclosure := enclosureIdentity(item)
	if err := saveStateJSON(path, cachedPublisherTranscript{Data: data, Enclosure: enclosure}); err != nil {
		t.Fatal(err)
	}

	args := []string{feed, item.Ref.ID, "2", "18s=-1.5s"}
	if err := reviewTranscriptEdition(args, strings.NewReader("\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, status := reviewedTranscript(item, data, enclosure); status != "" {
		t.Fatalf("cancel saved a review: %q", status)
	}
	if err := reviewTranscriptEdition(args, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	aligned, status := reviewedTranscript(item, data, enclosure)
	if !strings.Contains(status, "piecewise") || !aligned.Timed ||
		aligned.Cues[0].Start != 3*time.Second || aligned.Cues[0].End != 5*time.Second ||
		aligned.Cues[1] != untimed || aligned.Cues[2].Start != 18500*time.Millisecond ||
		aligned.Cues[2].End != 22500*time.Millisecond || data.Cues[0].Start != time.Second {
		t.Fatalf("unexpected piecewise result: %+v, %q", aligned, status)
	}
	item.Ref.URI = "https://example.test/replacement.ogg"
	if updated, _ := reviewedTranscript(item, data, enclosure); updated.Timed {
		t.Fatal("review was applied to a different enclosure")
	}
}

func TestPiecewiseTranscriptRejectsInvalidBoundaries(t *testing.T) {
	data := podcast.Transcript{Timed: true, Cues: []podcast.Cue{
		{Start: time.Second, End: 4 * time.Second, Text: "First"},
		{Start: 10 * time.Second, End: 12 * time.Second, Text: "Second"},
	}}
	for _, tc := range []struct {
		name     string
		segments []transcriptAlignmentSegment
	}{
		{"split cue", []transcriptAlignmentSegment{{3 * time.Second, time.Second}}},
		{"overlap", []transcriptAlignmentSegment{{5 * time.Second, -8 * time.Second}}},
		{"empty segment", []transcriptAlignmentSegment{{5 * time.Second, time.Second}, {6 * time.Second, 2 * time.Second}}},
		{"outside transcript", []transcriptAlignmentSegment{{15 * time.Second, time.Second}}},
		{"offset too large", []transcriptAlignmentSegment{{6 * time.Second, time.Hour}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := applyTranscriptSegments(data, 0, tc.segments); err == nil {
				t.Fatal("accepted invalid review")
			}
		})
	}
}
