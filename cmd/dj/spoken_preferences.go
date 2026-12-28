package main

import (
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type spokenPreference struct {
	Speed                       float64
	BackSeconds, ForwardSeconds int
	IntroSeconds, OutroSeconds  int
}

type spokenPreferenceFile struct {
	Podcasts      map[string]spokenPreference
	Audiobooks    map[string]spokenPreference
	EpisodeSpeeds map[string]float64 `json:",omitempty"`
}

func podcastEpisodeSpeedKey(feed, episodeID string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(feed+"\x00"+episodeID)))
}

func setPodcastEpisodeSpeed(feed, episodeID string, speed float64) error {
	if strings.TrimSpace(feed) == "" || strings.TrimSpace(episodeID) == "" || len(episodeID) > 4096 || len(feed) > 4096 {
		return fmt.Errorf("provide the exact podcast feed URL and episode ID")
	}
	if speed != 0 && !slices.Contains(spokenSpeeds, speed) {
		return fmt.Errorf("unsupported spoken speed %g", speed)
	}
	file, err := appConfigPath("spoken-preferences.json")
	if err != nil {
		return err
	}
	return withStateLock(file, func() error {
		settings, err := readOptionalJSON[spokenPreferenceFile](file)
		if err != nil {
			return err
		}
		key := podcastEpisodeSpeedKey(feed, episodeID)
		if speed == 0 {
			delete(settings.EpisodeSpeeds, key)
		} else {
			if settings.EpisodeSpeeds == nil {
				settings.EpisodeSpeeds = make(map[string]float64)
			}
			settings.EpisodeSpeeds[key] = speed
		}
		return saveStateJSON(file, settings)
	})
}

func preferenceForMedia(item source.MediaItem) spokenPreference {
	if !isSpokenWord(item) {
		return spokenPreference{}
	}
	file, err := appConfigPath("spoken-preferences.json")
	if err != nil {
		return spokenPreference{}
	}
	settings, err := readOptionalJSON[spokenPreferenceFile](file)
	if err != nil {
		return spokenPreference{}
	}
	if item.Kind == source.MediaEpisode {
		preference := settings.Podcasts[item.Ref.Source.URI]
		if speed := settings.EpisodeSpeeds[podcastEpisodeSpeedKey(item.Ref.Source.URI, item.Ref.ID)]; slices.Contains(spokenSpeeds, speed) {
			preference.Speed = speed
		}
		return preference
	}
	return settings.Audiobooks[path.Dir(item.Ref.ID)]
}

func (m model) spokenSeek(defaultDelta time.Duration) time.Duration {
	if !m.SourceMedia.Valid() {
		return defaultDelta
	}
	p := m.SpokenItemPreference
	if defaultDelta < 0 && p.BackSeconds > 0 && p.BackSeconds <= 600 {
		return -time.Duration(p.BackSeconds) * time.Second
	}
	if defaultDelta > 0 && p.ForwardSeconds > 0 && p.ForwardSeconds <= 600 {
		return time.Duration(p.ForwardSeconds) * time.Second
	}
	return defaultDelta
}

func (m model) spokenIntro(duration time.Duration) time.Duration {
	intro := time.Duration(m.SpokenItemPreference.IntroSeconds) * time.Second
	if intro <= 0 || intro > 10*time.Minute || duration <= 2*intro {
		return 0
	}
	return intro
}

func (m model) maybeSkipSpokenOutro(snapshot playbackSnapshot) model {
	outro := time.Duration(m.SpokenItemPreference.OutroSeconds) * time.Second
	if m.SpokenOutroSkipped || m.ExcerptRoot != 0 || m.SleepTimer.RootID == m.PlayingEntryID || outro <= 0 || outro > 10*time.Minute ||
		!isSpokenWord(m.SourceMedia) || !snapshot.Audible || snapshot.Duration <= 2*outro || snapshot.Position < snapshot.Duration-outro || m.Player == nil {
		return m
	}
	m.SpokenOutroSkipped = true
	if err := m.Player.Seek(snapshot.Duration, true); err != nil {
		m.PlaybackStatus = "Could not skip the configured outro."
	}
	return m
}

func (m model) preferredSpokenSpeed(item source.MediaItem) float64 {
	if !isSpokenWord(item) {
		return 1
	}
	speed := preferenceForMedia(item).Speed
	if slices.Contains(spokenSpeeds, speed) {
		return speed
	}
	return m.spokenSpeed()
}
