package main

import (
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

func TestReviewedBackupEvidenceSuppressesTimedLyrics(t *testing.T) {
	now := time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)
	primary := backupObservation{Artist: " Artist ", Title: "Track", Boundary: now.Add(-time.Minute)}
	backup := backupObservation{Artist: "artist", Title: "Track", Boundary: primary.Boundary.Add(3 * time.Second)}
	e, err := compareBackupEvidence([]backupEvidencePair{{primary, backup}}, now)
	if err != nil || e.IdentityMismatches != 0 || e.TimingMismatches != 1 || !e.blocksTiming(now) || e.blocksTiming(now.AddDate(0, 0, 31)) {
		t.Fatalf("unexpected dated evidence %+v, %v", e, err)
	}
	m := model{CurrentStationID: "station", LastTrack: "track",
		RadioLyricsClock: radioLyricClock{track: "track", anchored: true, backupMismatch: true},
		Song:             music.Song{Lyrics: "Plain fixture", Timeline: []music.Cue{{Time: time.Second}}}}
	if got := m.playbackLyricsSong(); got.Lyrics == "" || len(got.Timeline) != 0 {
		t.Fatalf("unexpected lyrics: %+v", got)
	}
	next, _ := m.applyRadioPublisherLyrics(radioPublisherLyricsMsg{
		ok: true, track: m.LastTrack, station: m.CurrentStationID,
		play: publisherRadioPlay{LivePerformance: true},
	}, now)
	if next.(model).RadioLyricsLiveVersion {
		t.Fatal("a mismatched backup accepted publisher recording data")
	}
}

func TestStalledRadioCannotCarryCuesAcrossNewAiring(t *testing.T) {
	now := time.Now()
	c := radioLyricClock{track: "old", root: 1, entry: 1, anchored: true, playing: true, sample: now, position: time.Minute}
	c.samplePlayback(playbackSnapshot{RootID: 1, EntryID: 1, Valid: true, Position: time.Minute + time.Second}, now.Add(5*TickRate))
	if c.anchored || !c.lostAnchor {
		t.Fatal("stalled clock retained a timing anchor")
	}
	m := model{CurrentStationID: "station", LastTrack: "new", LyricsRequest: 2, LyricsState: lyricsSearching, RadioLyricsClock: c}
	next, _ := m.updateLyrics(lrclibSongMsg{TrackID: "old", Request: 1, Song: music.Song{Lyrics: "Old cue"}})
	if next.(model).Song.Lyrics != "" {
		t.Fatal("old airing supplied lyrics after stall")
	}
}

func TestDJWindowsFlagOverlapsAndMissedBusyStarts(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	sets := []savedDJSet{{Name: "Early", Length: 30 * time.Minute}, {Name: "Later", Length: 30 * time.Minute}}
	rules := []djScheduleRule{{Set: "Early", At: "09:00", Days: []string{"mon"}, AutoStart: true}}
	at := now.Add(20 * time.Minute)
	if got := overlappingDJWindows(rules, sets, at, "Later", -1); len(got) != 1 || got[0] != "Early" {
		t.Fatalf("unexpected overlap: %v", got)
	}
	if got := overlappingDJWindows(rules, sets, now.Add(30*time.Minute), "Later", -1); len(got) != 0 {
		t.Fatalf("adjacent airings overlap: %v", got)
	}
	if _, _, ok := missedScheduledStart(rules, now.Add(-time.Minute), now, false); ok {
		t.Fatal("idle exact start was marked missed")
	}
	if _, when, ok := missedScheduledStart(rules, now.Add(-time.Minute), now, true); !ok || !when.Equal(now) {
		t.Fatal("busy exact start was not reported")
	}
	if _, when, ok := missedScheduledStart(rules, now.Add(-time.Minute), now.Add(7*time.Minute), false); !ok || !when.Equal(now) {
		t.Fatal("slept-through start was not reported")
	}
}

func TestPlayScheduleReconcilesFreshMovesAndCancellations(t *testing.T) {
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	slot := scheduledListen{StationID: "station", ShowID: "show", Title: "Morning", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)}
	state := playScheduleState{Enabled: true, Until: now.Add(8 * time.Hour), Slots: []scheduledListen{slot}}
	row := showAiring{Show: followedRadioShow{StationID: "station"}, Program: radioProgram{ShowID: "show", Title: "Morning", Start: slot.Start.Add(10 * time.Minute), End: slot.End}}
	row.Cached = true
	if _, message := reconcilePlaySchedule(state, []showAiring{row}, now); message != "" {
		t.Fatal("cached listing changed a lineup")
	}
	row.Cached = false
	state, message := reconcilePlaySchedule(state, []showAiring{row}, now)
	if !state.Slots[0].Start.Equal(row.Program.Start) || !strings.Contains(message, "updated") {
		t.Fatalf("move ignored: %q", message)
	}
	row.Program.Cancelled = true
	state, message = reconcilePlaySchedule(state, []showAiring{row}, now)
	if !state.Skipped[0] || !strings.Contains(message, "removed") {
		t.Fatalf("cancellation ignored: %q", message)
	}
}

func TestRadioInterludeDescribesCurrentAndMovedShows(t *testing.T) {
	now := time.Now()
	saved := radioProgram{Title: "Morning", ShowID: "show", Start: now.Add(-time.Hour), End: now.Add(-time.Minute)}
	changed := saved
	changed.Start, changed.End = now.Add(time.Minute), now.Add(time.Hour)
	if got := describeInterludeShow(saved, []radioProgram{changed}, now); !strings.Contains(got, "next airs") {
		t.Fatal(got)
	}
	changed.Start = now.Add(-time.Minute)
	if got := describeInterludeShow(saved, []radioProgram{changed}, now); !strings.Contains(got, "currently on air") {
		t.Fatal(got)
	}
}
