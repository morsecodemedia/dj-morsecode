package main

import (
	"slices"
	"strings"
	"time"
)

func (m model) radioLyricTimingStatus(now time.Time) string {
	clock := m.RadioLyricsClock
	switch {
	case m.RadioLyricsLiveVersion:
		return "plain lyrics · publisher identifies a live version"
	case m.LyricsState == lyricsRejected:
		return "lyrics rejected for this recording"
	case m.LyricsState == lyricsSearching:
		return "waiting for lyric lookup"
	case strings.Contains(m.LyricMatchReason, "conflicting") || strings.Contains(m.LyricMatchReason, "disagree"):
		return "recording or cue timing is ambiguous"
	case len(m.Song.Timeline) == 0:
		if m.Song.Lyrics != "" {
			return "plain lyrics · timed version unconfirmed"
		}
		return "no lyrics available"
	case clock.lostAnchor:
		return "waiting for timing anchor after a playback discontinuity"
	case !clock.anchored || clock.track != m.LastTrack:
		return "waiting for a track boundary or publisher timing anchor"
	case clock.sample.IsZero() || now.Sub(clock.sample) > 3*TickRate:
		return "waiting for a fresh playback sample"
	case !clock.playing:
		return "timing held while playback is paused or buffering"
	default:
		return "timed lyrics available"
	}
}

func calibrationStatistics(marks []radioCalibrationMark) (median, spread int64) {
	values := make([]int64, len(marks))
	for i, mark := range marks {
		values[i] = mark.Offset
	}
	slices.Sort(values)
	middle := len(values) / 2
	median = values[middle]
	if len(values)%2 == 0 {
		median = (values[middle-1] + median) / 2
	}
	return median, values[len(values)-1] - values[0]
}
