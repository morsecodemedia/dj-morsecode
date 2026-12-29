package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func TestDJStoryUsesAcceptedRecordingAndKeepsSourceInTrackContext(t *testing.T) {
	const trackID = "playing"
	m := model{LastTrack: trackID, Width: 100, Song: music.Song{Title: "Coming Home", Artist: "beabadoobee"}}
	msg := enrichmentMsg{
		TrackID: trackID,
		Status:  metadata.MatchAmbiguous,
		Match: metadata.EnrichmentMatch{Track: metadata.CanonicalTrack{
			Identifiers: []metadata.Identifier{{Scheme: metadata.IdentifierMusicBrainz, Value: "f0b167f5-1456-4d8f-8216-532e30617c37"}},
		}},
	}
	next, _ := m.updateEnrichment(msg)
	if next.(model).DJNote != "" || len(next.(model).TrackContext.Notes) != 0 {
		t.Fatal("ambiguous recording produced a curated note")
	}
	msg.Status = metadata.MatchAccepted
	next, _ = m.updateEnrichment(msg)
	m = next.(model)
	if m.DJNote != "" || len(m.TrackPopups.pending) != 3 {
		t.Fatal("expected three scheduled facts and no immediate popup")
	}
	story := m.TrackPopups.pending[0].Text
	if !strings.Contains(story, "homesick") {
		t.Fatalf("accepted recording did not show its curated story: %q", story)
	}

	recordingNote := metadata.TrackNote{
		Text: "Part of this recording was made at Studio A.", Source: "MusicBrainz", URL: "https://musicbrainz.org/recording/fixture",
	}
	context := contextMsg{
		TrackID: trackID, OK: true,
		Context: metadata.TrackContext{Notes: []metadata.TrackNote{recordingNote}},
	}
	next, _ = m.updateContext(context)
	m = next.(model)
	if m.DJNote != "" || len(m.TrackPopups.pending) != 4 {
		t.Fatal("expected curated facts and the context fact to be queued")
	}
	m = m.clearTrackNote()
	rows := strings.Join(m.trackDetailsRows(), "\n")
	for _, want := range []string{story, "https://songexploder.net/beabadoobee", recordingNote.Text, recordingNote.URL} {
		if !strings.Contains(rows, want) {
			t.Fatalf("missing %q from Track Context after popup cleared", want)
		}
	}

	m = m.clearTrackState()
	next, _ = m.updateContext(context)
	if len(next.(model).TrackContext.Notes) != 0 {
		t.Fatal("late MusicBrainz response carried notes into another track")
	}
}

func TestTrackPopupWaitsForPlaybackAndPausesBetweenNotes(t *testing.T) {
	now := time.Now()
	m := model{LastTrack: "playing", PlayingEntryID: 1, EnrichmentStatus: metadata.MatchAccepted}
	m.addTrackPopup(metadata.TrackNote{Text: "An instrument credit.", Source: "MusicBrainz"})
	m.addTrackPopup(metadata.TrackNote{Text: "A release detail.", Source: "Publisher"})
	m.TrackPopups.heard = m.TrackPopups.next
	sample := playbackSnapshot{Valid: true, RootID: 1, Paused: true}
	m.advanceTrackPopups(sample, now)
	if m.DJNote != "" {
		t.Fatal("popup appeared while paused")
	}
	sample.Paused = false
	m.advanceTrackPopups(sample, now.Add(time.Second))
	if m.DJNote == "" || m.TrackPopups.shown != 1 {
		t.Fatal("scheduled popup did not appear")
	}
	m.DJNote = ""
	m.advanceTrackPopups(sample, now.Add(2*time.Second))
	if m.DJNote != "" {
		t.Fatal("second popup arrived too early")
	}
	m.TrackPopups.heard = m.TrackPopups.next
	m.advanceTrackPopups(sample, now.Add(3*time.Second))
	if m.DJNote == "" || m.TrackPopups.shown != 2 {
		t.Fatal("next sourced fact did not appear")
	}
}

func TestTrackPopupsShowTenDistinctFactsAndStop(t *testing.T) {
	m := model{LastTrack: "playing", PlayingEntryID: 1, EnrichmentStatus: metadata.MatchAccepted}
	for i := 1; i <= 11; i++ {
		note := metadata.TrackNote{Text: fmt.Sprintf("Fact %d", i), Source: "Publisher"}
		m.addTrackPopup(note)
		note.Source = "Another source"
		m.addTrackPopup(note)
	}
	sample := playbackSnapshot{Valid: true, RootID: 1}
	now := time.Now()
	seen := make(map[string]bool)
	for i := 0; i < 10; i++ {
		m.TrackPopups.heard = m.TrackPopups.next
		m.advanceTrackPopups(sample, now)
		if m.DJNote == "" || seen[m.DJNote] || strings.HasSuffix(m.DJNote, "Another source") {
			t.Fatalf("unexpected popup %d: %q", i+1, m.DJNote)
		}
		seen[m.DJNote] = true
		m.DJNote = ""
		now = now.Add(time.Minute)
	}
	m.TrackPopups.heard = m.TrackPopups.next
	m.advanceTrackPopups(sample, now)
	if m.DJNote != "" || m.TrackPopups.shown != 10 || len(m.TrackPopups.pending) != 1 {
		t.Fatalf("unexpected result after ten popups: %q, %+v", m.DJNote, m.TrackPopups)
	}
}

func TestReviewDJNoteSavesAndLoadsTenthFact(t *testing.T) {
	setStationImportConfig(t)
	const id = "f0b167f5-1456-4d8f-8216-532e30617c37"
	sink := observation.OpenUserListeningSink()
	for range 2 {
		if err := sink.RecordRadioListen(observation.RadioTrackListen{
			StationID: "fixture", Artist: "Fixture artist", Title: "Fixture song", RecordingID: id, PlayedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 10; i++ {
		input := fmt.Sprintf("Fact %d\nPublisher\nhttps://example.org/story\nyes\n", i)
		if err := reviewDJNote(id, strings.NewReader(input), io.Discard); err != nil {
			t.Fatalf("saving fact %d: %v", i, err)
		}
	}
	if notes := loadReviewedNotes(id); len(notes) != 10 || notes[9].Text != "Fact 10" {
		t.Fatalf("unexpected reviewed notes: %+v", notes)
	}
	if err := reviewDJNote(id, strings.NewReader(""), io.Discard); err == nil || !strings.Contains(err.Error(), "10 reviewed notes") {
		t.Fatalf("expected the review limit after ten notes, got %v", err)
	}
}

func TestCompanionEditionIncludesDistinctSourcedRecordingFacts(t *testing.T) {
	for title, minFacts := range map[string]int{"Closing Time": 3, "Life in a Northern Town": 4, "Fever": 4} {
		entries := (djNoteLibrary{Edition: 5, Query: title}).filtered()
		if len(entries) < minFacts {
			t.Fatalf("%s: got %d facts", title, len(entries))
		}
		seen := make(map[string]bool)
		for _, entry := range entries {
			if seen[entry.Note.Text] || entry.Note.Text == "" || entry.Note.Source == "" || !strings.HasPrefix(entry.Note.URL, "https://") {
				t.Fatalf("%s: invalid or duplicate fact %+v", title, entry)
			}
			seen[entry.Note.Text] = true
		}
	}
}
