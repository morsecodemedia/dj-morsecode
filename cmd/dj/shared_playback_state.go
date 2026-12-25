package main

import "time"

func (m model) refreshSharedPlaybackState(now time.Time) model {
	if now.Sub(m.LastSharedRefresh) < 3*time.Second {
		return m
	}
	m.LastSharedRefresh = now
	if m.MediaQueuePath != "" && !m.QueuePreflight.Open && m.NamedQueues.Mode == "" {
		if current, err := readQueueState(m.MediaQueuePath); err == nil {
			m.MediaQueue, m.SkippedMedia = current.Upcoming, current.Skipped
			count := len(m.MediaQueue)
			if m.SkippedQueueOpen {
				count = len(m.SkippedMedia)
			}
			m.MediaQueueIndex = min(m.MediaQueueIndex, max(0, count-1))
		}
	}
	if m.MediaProgressPath != "" && !m.SourceMedia.Valid() && !m.PendingMedia.Valid() {
		if positions, err := readMediaProgress(m.MediaProgressPath); err == nil {
			m.MediaPositions = positions
		}
	}
	return m
}

// Use wall time because the monotonic clock may stop while the OS sleeps.
func (m model) notePlaybackWake(now time.Time) model {
	wall := now.Round(0)
	woke := !m.LastPlaybackTick.IsZero() && wall.Sub(m.LastPlaybackTick) >= 20*time.Second
	m.LastPlaybackTick = wall
	if woke && m.CurrentStationID != "" && m.PendingEntryID == 0 && !m.LastPlayback.Paused {
		m.StationIdleSince = now.Add(-stationDropGracePeriod)
	}
	return m
}
