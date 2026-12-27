package main

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

const maxTrackPopups = 10

type trackPopups struct {
	pending     []metadata.TrackNote
	seen        []string
	last        time.Time
	heard, next time.Duration
	shown       int
}

func (m *model) addTrackPopup(note metadata.TrackNote) {
	p := &m.TrackPopups
	if m.EnrichmentStatus != metadata.MatchAccepted || note.Text == "" || note.Source == "" ||
		len(p.seen) >= 12 || slices.Contains(p.seen, note.Text) {
		return
	}
	p.seen = append(p.seen, note.Text)
	p.pending = append(p.pending, note)
	if p.next == 0 {
		p.next = p.heard + time.Duration(12+rand.IntN(17))*time.Second
	}
}

func (m *model) advanceTrackPopups(snapshot playbackSnapshot, now time.Time) {
	p := &m.TrackPopups
	elapsed := now.Sub(p.last)
	p.last = now
	if m.LastTrack == "" || m.EnrichmentStatus != metadata.MatchAccepted || !snapshot.Valid || snapshot.Paused || snapshot.IsIdle ||
		m.PendingEntryID != 0 || snapshot.RootID == 0 || snapshot.RootID != m.PlayingEntryID {
		return
	}
	if elapsed > 0 && elapsed <= 3*time.Second {
		p.heard += elapsed
	}
	if len(p.pending) == 0 || p.shown >= maxTrackPopups || p.heard < p.next || m.DJNote != "" ||
		snapshot.Duration > 0 && snapshot.Duration-snapshot.Position < djNoteDuration {
		return
	}
	index := rand.IntN(len(p.pending))
	note := p.pending[index]
	p.pending = slices.Delete(p.pending, index, index+1)
	p.shown++
	p.next = p.heard + time.Duration(22+rand.IntN(18))*time.Second
	m.DJNote, m.DJNoteForTrack, m.LastDJNote = note.Text+" · "+note.Source, true, now
}
