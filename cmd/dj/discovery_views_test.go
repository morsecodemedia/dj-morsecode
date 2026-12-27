package main

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type testDiscoverer func(source.DiscoveryRequest) []source.DiscoveryResult

func (d testDiscoverer) Discover(_ context.Context, req source.DiscoveryRequest) ([]source.DiscoveryResult, error) {
	return d(req), nil
}

func TestRelatedTracksFromHistoryAndNowPlaying(t *testing.T) {
	entry := history.Entry{Kind: history.KindTrack, Artist: "History Artist", Title: "History Song"}
	m := model{HistoryDetail: &entry, Width: 72, Height: 24, Discoverer: testDiscoverer(func(req source.DiscoveryRequest) []source.DiscoveryResult {
		if req.Kind != source.DiscoverySimilarTrack || req.Artist != entry.Artist || req.Title != entry.Title {
			t.Fatalf("related tracks requested with wrong seed: %+v", req)
		}
		return []source.DiscoveryResult{{Item: source.MediaItem{
			Artist: "Related Artist", Title: "Related Song", Ref: source.ItemRef{URI: "https://www.last.fm/music/a/_/b"},
		}}}
	})}
	next, cmd := m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	result := cmd()
	next, _ = next.Update(result)
	for _, want := range []string{"History Artist", "Related Artist", "https://www.last.fm/music/a/_/b"} {
		if !strings.Contains(next.View(), want) {
			t.Fatalf("no %q in view: %s", want, next.View())
		}
	}
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if next.(model).RelatedTracks.Open || next.(model).HistoryDetail == nil {
		t.Fatal("closing related tracks did not return to history detail")
	}
	m = model{Song: music.Song{Artist: "Now Artist", Title: "Now Song"}, CommandMode: controls.ModeEnhancements}
	next, cmd = m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if cmd != nil || !strings.Contains(next.View(), "LASTFM_API_KEY") {
		t.Fatal("missing Last.fm configuration should be actionable")
	}
}

func TestTrackContextProvenanceAndReleaseNote(t *testing.T) {
	m := model{
		LastTrack: "current", CurrentStationID: "z100", Song: music.Song{Artist: "Artist", Title: "Track"},
		EnrichmentStatus: metadata.MatchAccepted, EnrichmentMatch: metadata.EnrichmentMatch{
			Provider: "musicbrainz", Confidence: 0.95, Track: metadata.CanonicalTrack{Artist: "Artist", Title: "Track"},
		},
	}
	release := metadata.ReleaseContext{Title: "Album", Date: "2002-09", Provider: "musicbrainz"}
	context := metadata.TrackContext{
		Release: release,
		Tags:    []metadata.ContextTag{{Name: "soul", ArtistCount: 8, Providers: []string{"lastfm"}}},
	}
	next, _ := m.updateContext(contextMsg{TrackID: "old", Context: context, OK: true})
	if next.(model).DJNote != "" {
		t.Fatal("a stale track response displayed a note")
	}
	next, _ = m.updateContext(contextMsg{TrackID: "current", Context: context, OK: true})
	m = next.(model)
	if m.DJNote != "" || len(m.TrackPopups.pending) != 1 || m.TrackPopups.pending[0].Text != "Released on Album in 2002." {
		t.Fatalf("unexpected release popup schedule %+v", m.TrackPopups)
	}
	rows := strings.Join(m.trackDetailsRows(), "\n")
	for _, want := range []string{"95%", "Album  2002-09  [musicbrainz]", "soul  [lastfm, artist]"} {
		if !strings.Contains(rows, want) {
			t.Fatalf("no %q in context rows:\n%s", want, rows)
		}
	}
	m = m.clearTrackNote()
	m.LastDJNote = time.Now()
	m.noteTrackRelease(release, m.LastDJNote.Add(time.Minute))
	if m.DJNote != "" {
		t.Fatal("release note ignored shared cooldown")
	}
	m.EnrichmentStatus = metadata.MatchAmbiguous
	if !strings.Contains(strings.Join(m.trackDetailsRows(), "\n"), "match uncertain") {
		t.Fatal("ambiguous match was not distinguished")
	}
}

func TestFollowModeFitsPaneAndExits(t *testing.T) {
	m := model{
		CurrentStationID: "z100", Song: music.Song{Artist: "Artist", Title: "Track"},
		LastPlayback: playbackSnapshot{Paused: true, Muted: true}, CommandMode: controls.ModeInfo,
		Width: 22, Height: 2,
	}
	next, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	view := next.View()
	if !strings.Contains(view, "Ⅱ Muted Z100") || !strings.Contains(view, "Artist – Track") {
		t.Fatalf("missing station, track, or transport: %s", view)
	}
	lines := strings.Split(view, "\n")
	if len(lines) != m.Height || ansi.StringWidth(lines[0]) > m.Width || ansi.StringWidth(lines[1]) > m.Width {
		t.Fatalf("Follow Mode overflowed pane: %s", view)
	}
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEscape})
	if next.(model).FollowMode {
		t.Fatal("Esc did not exit Follow Mode")
	}
}
