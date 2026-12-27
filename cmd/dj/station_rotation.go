package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

const rotationBoundaryWait = 2 * time.Minute
const rotationRetryInterval = 30 * time.Second

type stationRotation struct {
	Deadline time.Time
	RetryAt  time.Time
	Track    metadata.PlaybackItem
}

func (m model) scheduledStationRotation(now time.Time, snapshot playbackSnapshot, previous metadata.PlaybackItem, observed bool) (model, bool) {
	if m.DJSet.active() && m.DJSet.Phase == 0 {
		opening := m.DJSet.Custom[0]
		if opening.BroadcastSeconds > 0 && opening.ShowStation == m.CurrentStationID {
			return m, false
		}
	}
	if !snapshot.IsRadio || snapshot.Paused || snapshot.IsIdle || !m.shouldRotateStation(now) {
		return m, false
	}
	rotation := &m.StationRotation
	if now.Before(rotation.RetryAt) {
		return m, false
	}
	if rotation.Deadline.IsZero() {
		rotation.Deadline = now.Add(rotationBoundaryWait)
		rotation.Track = previous
	}
	if !rotation.Track.HasTrackIdentity() && observed {
		rotation.Track = m.PlaybackItem
	}
	boundary := observed && (m.PlaybackItem.Type == metadata.PlaybackProgram ||
		m.PlaybackItem.Type == metadata.PlaybackAdvertisement ||
		rotation.Track.HasTrackIdentity() && m.PlaybackItem.HasTrackIdentity() && !rotation.Track.SameTrackIdentity(m.PlaybackItem))
	if !boundary && now.Before(rotation.Deadline) {
		return m, false
	}
	next := m.nextStation()
	if next.PendingEntryID == 0 {
		next.StationRotation = stationRotation{RetryAt: now.Add(rotationRetryInterval)}
	}
	return next, next.PendingEntryID != 0
}
