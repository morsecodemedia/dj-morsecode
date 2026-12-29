package main

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

type radioMetadataOrder struct {
	root, entry          int64
	current, previous    metadata.PlaybackItem
	changed, repeatSince time.Time
}

// Hold a brief reappearance of the previous track. Sustained metadata can
// still describe a real repeat or a station correction.
func (m model) guardRadioMetadata(snapshot playbackSnapshot, now time.Time) (model, playbackSnapshot) {
	g := &m.RadioMetadataOrder
	if !snapshot.IsRadio || !snapshot.Valid || snapshot.RootID == 0 {
		return m, snapshot
	}
	if g.root != snapshot.RootID || g.entry != snapshot.EntryID {
		*g = radioMetadataOrder{root: snapshot.RootID, entry: snapshot.EntryID}
	}
	item := metadata.Normalize(snapshot.Metadata)
	if !item.HasTrackIdentity() {
		if item.Observed() {
			g.current, g.previous = metadata.PlaybackItem{}, metadata.PlaybackItem{}
		}
		g.repeatSince = time.Time{}
		return m, snapshot
	}
	if g.current.SameTrackIdentity(item) {
		g.repeatSince = time.Time{}
		return m, snapshot
	}
	if g.previous.SameTrackIdentity(item) && now.Sub(g.changed) <= 12*time.Second {
		if g.repeatSince.IsZero() {
			g.repeatSince = now
		}
		if now.Sub(g.repeatSince) < time.Second {
			snapshot.Metadata = nil
			return m, snapshot
		}
	}
	g.previous, g.current, g.changed, g.repeatSince = g.current, item, now, time.Time{}
	return m, snapshot
}
