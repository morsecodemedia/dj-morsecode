package main

import (
	"path"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type spokenPreference struct {
	Speed                       float64
	BackSeconds, ForwardSeconds int
	IntroSeconds, OutroSeconds  int
}

type spokenPreferenceFile struct {
	Podcasts   map[string]spokenPreference
	Audiobooks map[string]spokenPreference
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
		return settings.Podcasts[item.Ref.Source.URI]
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
