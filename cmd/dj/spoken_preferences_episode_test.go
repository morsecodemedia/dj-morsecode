package main

import (
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestPodcastEpisodeSpeedOverridesFeedPreference(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{ID: "episode-1", Source: source.Source{URI: "https://feed.example/rss"}}}
	file, err := appConfigPath("spoken-preferences.json")
	if err != nil {
		t.Fatal(err)
	}
	base := spokenPreference{Speed: 1.25, BackSeconds: 18, IntroSeconds: 20}
	if err := saveStateJSON(file, spokenPreferenceFile{Podcasts: map[string]spokenPreference{item.Ref.Source.URI: base}}); err != nil {
		t.Fatal(err)
	}
	if err := setPodcastEpisodeSpeed(item.Ref.Source.URI, item.Ref.ID, 1.75); err != nil {
		t.Fatal(err)
	}
	if got := preferenceForMedia(item); got.Speed != 1.75 || got.BackSeconds != base.BackSeconds || got.IntroSeconds != base.IntroSeconds {
		t.Fatalf("override %+v", got)
	}
	other := item
	other.Ref.Source.URI = "https://different.example/rss"
	if got := preferenceForMedia(other); got.Speed != 0 {
		t.Fatalf("other feed %+v", got)
	}
	if err := setPodcastEpisodeSpeed(item.Ref.Source.URI, item.Ref.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := preferenceForMedia(item); got != base {
		t.Fatalf("fallback %+v", got)
	}
}
