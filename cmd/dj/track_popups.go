package main

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

const maxTrackPopups = 10
const maxDJNoteRecency = 512

type djNoteRecency struct {
	Key string    `json:"key"`
	At  time.Time `json:"at"`
}

const djNoteRecencyFile = "dj-note-recency.json"

func loadDJNoteRecency(path string) []djNoteRecency {
	entries, err := readOptionalJSON[[]djNoteRecency](path)
	if err != nil {
		return nil
	}
	return entries[max(0, len(entries)-maxDJNoteRecency):]
}

func djNoteKey(recording, text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(recording+"\x00"+text)))
}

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
	index := leastRecentlyShownDJNote(p.pending, musicBrainzRecordingID(m.EnrichmentMatch.Track))
	note := p.pending[index]
	p.pending = slices.Delete(p.pending, index, index+1)
	p.shown++
	p.next = p.heard + time.Duration(22+rand.IntN(18))*time.Second
	m.DJNote, m.DJNoteForTrack, m.LastDJNote = note.Text+" · "+note.Source, true, now
	markDJNoteShown(musicBrainzRecordingID(m.EnrichmentMatch.Track), note.Text, now)
}

func leastRecentlyShownDJNote(notes []metadata.TrackNote, recording string) int {
	if len(notes) < 2 {
		return 0
	}
	path, err := appConfigPath(djNoteRecencyFile)
	if err != nil {
		return rand.IntN(len(notes))
	}
	return selectDJNoteByRecency(notes, recording, loadDJNoteRecency(path), rand.IntN)
}

func selectDJNoteByRecency(notes []metadata.TrackNote, recording string, entries []djNoteRecency, choose func(int) int) int {
	oldest := time.Time{}
	var choices []int
	for i, note := range notes {
		at := time.Time{}
		key := djNoteKey(recording, note.Text)
		for _, entry := range entries {
			if entry.Key == key {
				at = entry.At
			}
		}
		if len(choices) == 0 || at.Before(oldest) {
			oldest, choices = at, []int{i}
		} else if at.Equal(oldest) {
			choices = append(choices, i)
		}
	}
	return choices[choose(len(choices))]
}

func markDJNoteShown(recording, text string, now time.Time) {
	path, err := appConfigPath(djNoteRecencyFile)
	if err != nil {
		return
	}
	_ = withStateLock(path, func() error {
		entries := loadDJNoteRecency(path)
		key := djNoteKey(recording, text)
		entries = slices.DeleteFunc(entries, func(entry djNoteRecency) bool { return entry.Key == key })
		entries = append(entries, djNoteRecency{Key: key, At: now})
		return saveStateJSON(path, entries[max(0, len(entries)-maxDJNoteRecency):])
	})
}
