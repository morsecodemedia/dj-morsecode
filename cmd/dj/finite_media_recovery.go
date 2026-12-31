package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type mediaFailure string

const (
	failureUnknown       mediaFailure = "playback"
	failureTransport     mediaFailure = "temporary transport"
	failureMissing       mediaFailure = "missing media"
	failureAuthorization mediaFailure = "authorization"
)

func classifyMediaFailure(detail string) mediaFailure {
	text := strings.ToLower(detail)
	switch {
	case strings.Contains(text, "401"), strings.Contains(text, "403"), strings.Contains(text, "permission denied"), strings.Contains(text, "unauthorized"), strings.Contains(text, "forbidden"):
		return failureAuthorization
	case strings.Contains(text, "404"), strings.Contains(text, "410"), strings.Contains(text, "no such file"), strings.Contains(text, "not found"), strings.Contains(text, "local file is unavailable"):
		return failureMissing
	case strings.Contains(text, "timed out"), strings.Contains(text, "timeout"), strings.Contains(text, "connection reset"), strings.Contains(text, "connection refused"),
		strings.Contains(text, "503"), strings.Contains(text, "502"), strings.Contains(text, "504"), strings.Contains(text, "network unreachable"):
		return failureTransport
	default:
		return failureUnknown
	}
}

func compatibleMediaCheckpoint(a, b source.MediaItem) bool {
	if a.Kind != b.Kind || a.Duration <= 0 || b.Duration <= 0 || (a.Duration-b.Duration).Abs() > 2*time.Second {
		return false
	}
	if a.RecordingID != "" && b.RecordingID != "" {
		return strings.EqualFold(a.RecordingID, b.RecordingID)
	}
	return a.ISRC != "" && strings.EqualFold(a.ISRC, b.ISRC)
}

func (m model) retryFiniteMedia(item source.MediaItem, failure mediaFailure, now time.Time) (model, bool) {
	if failure != failureTransport || m.Player == nil || m.FiniteMediaRetried ||
		m.ExcerptRoot != 0 || len(m.PlayingBook.Items) > 0 || m.MixedStage.Active || m.SleepTimer.RootID != 0 {
		return m, false
	}
	switch item.Ref.Source.Kind {
	case source.KindPodcast, source.KindJellyfin, source.KindNavidrome:
	default:
		return m, false
	}
	if item.Ref.Source.Kind == source.KindPodcast {
		if path, _ := localPodcastEpisode(item); path != "" {
			return m, false
		}
	}
	offset := max(m.PendingMediaOffset, m.mediaPosition(item))
	fromQueue, bookmark := m.PlayingFromQueue, m.SavedTrackPlayback
	next, started := m.loadSourceMediaForSet(item, false, true, true)
	if !started {
		return next, false
	}
	next.FiniteMediaRetried = true
	next.PlayingFromQueue, next.SavedTrackPlayback = fromQueue, bookmark
	next.PendingMediaOffset = offset
	next.PlaybackStatus = fmt.Sprintf("Retrying once after a %s failure.", failure)
	return next.notePlaybackIncident(now, incidentRecovery, time.Time{}), true
}

func (m model) sourceMediaFailure(item source.MediaItem, fallback mediaFailure) mediaFailure {
	var status int
	switch item.Ref.Source.Kind {
	case source.KindJellyfin:
		status = m.jellyfinFor(item).StreamFailureStatus()
	case source.KindPodcast:
		if path, _ := localPodcastEpisode(item); path != "" {
			return fallback
		}
		status = m.PodcastRelay.FailureStatus()
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return failureAuthorization
	case http.StatusNotFound, http.StatusGone:
		return failureMissing
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return failureTransport
	default:
		return fallback
	}
}
