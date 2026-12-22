package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestStationPreviewStopsWhenLeavingReview(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	stub := "#!/bin/sh\nprintf 'DJ_PREVIEW|0.5|44100||Artist|Title\\r'\nexec /bin/sleep 120\n"
	if err := os.WriteFile(filepath.Join(dir, "mpv"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	draft := stationImportDraft{Proposal: radio.StationProposal{StreamURL: "https://example.net/radio"}}
	m := model{Directory: stationDirectory{Open: true, Draft: &draft}}
	next, command := m.toggleStationPreview()
	m = next.(model)
	t.Cleanup(m.Directory.StopPreview)
	msg := command().(stationPreviewMsg)
	if msg.Done || !strings.Contains(msg.Status, "Artist - Title") {
		t.Fatalf("unexpected preview message: %+v", msg)
	}
	events := m.Directory.PreviewEvents
	next, _ = m.updateDirectoryKey(tea.KeyMsg{Type: tea.KeyEsc})
	if state := next.(model).Directory; state.Draft != nil || state.StopPreview != nil {
		t.Fatal("preview stayed active outside review")
	}
	select {
	case finished := <-events:
		if !finished.Done {
			t.Fatalf("preview continued after cancel: %+v", finished)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("preview process did not stop promptly")
	}
}

func TestStationSamplesAndSuggestedNameAreExplicitEvidence(t *testing.T) {
	samples := stationTrackSamples([]string{"Artist - Song", "artist - song", "Show promo", "Second - Title - Remix"})
	if len(samples) != 2 || samples[1].Title != "Title - Remix" {
		t.Fatalf("unexpected ICY sample: %+v", samples)
	}
	proposal := radio.StationProposal{Name: "Original"}
	name := &radio.FieldEvidence{Value: "Suggested", Source: "Classifier via ICY name", Text: "Original"}
	draft := stationImportDraft{Proposal: proposal, NameSuggestion: name, Evidence: make(map[string][]radio.FieldEvidence)}
	m := model{Directory: stationDirectory{Draft: &draft}}
	if !strings.Contains(m.renderStationDirectory(), "Suggested name") || draft.Proposal.Name != "Original" {
		t.Fatal("suggested name replaced the current name before review")
	}
	m = m.updateDirectoryReview(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if m.Directory.Draft.Proposal.Name != "Suggested" || len(m.Directory.Draft.reviewedFields()["name"]) != 1 {
		t.Fatal("approval did not retain classifier evidence")
	}
}

func TestSpokenStationDoesNotTreatShowAsTrack(t *testing.T) {
	snapshot := playbackSnapshot{Metadata: map[string]string{"icy-title": "Host - Morning News", "presenter": "Host"}}
	result := spokenStationItem(snapshot, metadata.Normalize(snapshot.Metadata))
	if result.IsTrack() || result.Type != metadata.PlaybackProgram || result.Title != "Host - Morning News" || result.Artist != "Host" {
		t.Fatalf("unexpected program: %+v", result)
	}
	snapshot.Title, snapshot.Artist, snapshot.Album = "Song", "Artist", "Album"
	result = spokenStationItem(snapshot, metadata.Normalize(snapshot.Metadata))
	if !result.IsTrack() || result.Title != "Song" {
		t.Fatalf("explicit track metadata was lost: %+v", result)
	}
}

func TestLyricRejectionSurvivesVersionLookup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := model{Song: music.Song{Artist: "Artist", Title: "Track", Album: "Live", Lyrics: "wrong"}, LyricsState: lyricsRemote, LyricsLookupDuration: 3 * time.Minute}
	m = m.updateTrackDetails("x")
	if m.LyricsState != lyricsRejected || m.Song.Lyrics != "" {
		t.Fatal("rejection did not remove lyrics")
	}
	reopened := model{Song: music.Song{Artist: "Artist", Title: "Track", Album: "Live"}}
	reopened, command := reopened.startLyricsLookup("Artist", "Track", 3*time.Minute)
	if command != nil || reopened.LyricsState != lyricsRejected {
		t.Fatal("recording version fetched again after rejection")
	}
	reopened.Song.Album = "Studio"
	_, command = reopened.startLyricsLookup("Artist", "Track", 3*time.Minute)
	if command == nil {
		t.Fatal("rejection blocked a different album")
	}
}

func TestMusicLinksPortableBackupRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	address := "https://open.spotify.com/track/1a2b3c4d5e6f7g8h9i0jKl"
	link, err := parseMusicLink(address)
	if err != nil {
		t.Fatal(err)
	}
	link.Label = "A saved song"
	dir, err := musicLinksDir()
	if err != nil {
		t.Fatal(err)
	}
	item := filepath.Join(dir, link.filename())
	if err := saveStateJSON(item, link); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup.json")
	if err := exportState(backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(item); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := importState(backup, strings.NewReader("yes\n"), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	links, err := readMusicLinks(dir)
	if err != nil || len(links) != 1 || links[0].URL != address || links[0].Label != link.Label {
		t.Fatalf("restored music links: %+v, %v", links, err)
	}
}
