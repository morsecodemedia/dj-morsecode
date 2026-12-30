package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestCalibrationHistoryRestoresPreviousCorrection(t *testing.T) {
	setStationImportConfig(t)
	s := radio.Station{ID: "fixture", StreamURL: "https://example.test/radio"}
	config, _ := appConfigPath(radioEndpointOffsetsFile)
	key := radioEndpointKey(s.ID, s.StreamURL)
	first, second := endpointCorrection{300, true}, endpointCorrection{500, true}
	if err := changeEndpointCorrection(config, key, endpointCorrection{}, first, 3, 110); err != nil {
		t.Fatal(err)
	}
	if err := changeEndpointCorrection(config, key, first, second, 4, 80); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reviewEndpointCalibration(s, []string{"history", s.ID, "1"}, nil, &out); err != nil || !strings.Contains(out.String(), "4 marks · 80 ms spread") {
		t.Fatalf("%s %v", out.String(), err)
	}
	if err := reviewEndpointCalibration(s, []string{"undo", s.ID, "1", "1"}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	offsets, err := readOptionalJSON[map[string]int64](config)
	if err != nil || correctionAt(offsets, key) != first {
		t.Fatalf("%v %v", offsets, err)
	}
	if err := changeEndpointCorrection(config, key, second, first, 0, 0); !errors.Is(err, errStateChanged) {
		t.Fatalf("stale change: %v", err)
	}
}

func TestLyricCoveragePruneKeepsOtherStations(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now().UTC()
	for _, id := range []string{"one", "two"} {
		if err := recordLyricCoverage(id, lrclibSongMsg{RadioResponse: true, RadioMissing: true}, now); err != nil {
			t.Fatal(err)
		}
	}
	day := now.Format(time.DateOnly)
	if err := manageLyricCoveragePrivacy([]string{day, day, "one", "--apply"}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	path, _ := appConfigPath(lyricCoverageFile)
	reopened, err := readOptionalJSON[map[string]map[string]lyricCoverage](path)
	if err != nil || len(reopened[day]) != 1 || reopened[day]["two"].Missing != 1 {
		t.Fatalf("%v %v", reopened, err)
	}
}

func TestApprovedEpisodeAliasesKeepStableIdentityWithoutCollision(t *testing.T) {
	setStationImportConfig(t)
	path, _ := appConfigPath(podcastEpisodeAliasesFile)
	feed := podcast.Feed{URL: "https://example.test/feed", Episodes: []source.MediaItem{{Ref: source.ItemRef{ID: "new"}}}}
	if err := saveStateJSON(path, map[string]map[string]string{feed.URL: {"new": "old"}}); err != nil {
		t.Fatal(err)
	}
	if got := applyEpisodeAliases(feed); got.Episodes[0].Ref.ID != "old" || feed.Episodes[0].Ref.ID != "new" {
		t.Fatal(got)
	}
	feed.Episodes = append(feed.Episodes, source.MediaItem{Ref: source.ItemRef{ID: "old"}})
	if got := applyEpisodeAliases(feed); got.Episodes[0].Ref.ID != "new" {
		t.Fatal(got)
	}
}
