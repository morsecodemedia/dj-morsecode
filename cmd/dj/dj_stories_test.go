package main

import (
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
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
	story := m.DJNote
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
	if m.DJNote != story {
		t.Fatal("automatic note displaced the curated story during cooldown")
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

func TestAutomaticDJNoteTakesPriorityOverReleaseAndHonorsCooldown(t *testing.T) {
	m := model{LastTrack: "playing", EnrichmentStatus: metadata.MatchAccepted, LastDJNote: time.Now()}
	msg := contextMsg{
		TrackID: "playing", OK: true,
		Context: metadata.TrackContext{
			Release: metadata.ReleaseContext{Title: "Album", Date: "2000", Provider: "musicbrainz"},
			Notes:   []metadata.TrackNote{{Text: "Guest Artist contributed vocals to this track.", Source: "MusicBrainz"}},
		},
	}
	next, _ := m.updateContext(msg)
	if next.(model).DJNote != "" || len(next.(model).TrackContext.Notes) != 1 {
		t.Fatal("cooldown should hide the popup while keeping the context")
	}
	m.LastDJNote = m.LastDJNote.Add(-djNoteCooldown)
	next, _ = m.updateContext(msg)
	if next.(model).DJNote != msg.Context.Notes[0].Text {
		t.Fatal("expected automatic note before release fallback")
	}
}
