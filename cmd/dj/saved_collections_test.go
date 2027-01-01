package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestNamedQueueManagementPreservesActiveQueue(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Title: "One"}
	m := model{MediaQueue: []source.MediaItem{item}}.openNamedQueues("name")
	m.NamedQueues.Name = "Morning"
	m = m.updateNamedQueues(tea.KeyMsg{Type: tea.KeyEnter}).openNamedQueues("browse")
	m = m.updateNamedQueues(listeningToolKey("/"))
	m.NamedQueues.Name = "morning"
	m = m.updateNamedQueues(tea.KeyMsg{Type: tea.KeyEnter})
	m = m.updateNamedQueues(listeningToolKey("r"))
	m.NamedQueues.Name = "Evening"
	m = m.updateNamedQueues(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.NamedQueues.filtered()) != 0 {
		t.Fatal("renamed queue matched old search")
	}
	m = m.openNamedQueues("browse").updateNamedQueues(listeningToolKey("d"))
	if !strings.Contains(m.renderNamedQueues(), "1 items") || len(m.NamedQueues.Queues) != 1 {
		t.Fatal("missing removal preview")
	}
	m = m.updateNamedQueues(listeningToolKey("y"))
	if len(m.NamedQueues.Queues) != 0 || !slices.Equal(m.MediaQueue, []source.MediaItem{item}) {
		t.Fatal("queue removal affected playback queue")
	}
}

func TestPortableCollectionsRestoreToNewLocalLibrary(t *testing.T) {
	setStationImportConfig(t)
	old := t.TempDir()
	book := source.MediaItem{Kind: source.MediaAudiobook, Title: "Book", Ref: source.ItemRef{ID: "book.m4b", URI: filepath.Join(old, "book.m4b"), Source: source.Source{Kind: source.KindLocal, URI: old}}}
	dir, err := queuePresetsDir()
	if err != nil {
		t.Fatal(err)
	}
	queue := namedQueue{Name: "Books", Items: []source.MediaItem{book}}
	if err := saveStateJSON(filepath.Join(dir, queue.filename()), queue); err != nil {
		t.Fatal(err)
	}
	momentDir, _ := mediaBookmarksDir(book)
	if err := saveStateJSON(filepath.Join(momentDir, "bookmark.json"), mediaBookmark{Name: "Scene", Item: book, Position: time.Minute}); err != nil {
		t.Fatal(err)
	}
	id := "15e883d4-a77c-4bc8-aa2b-42209946b42e"
	notePath, _ := personalDJNotePath(id)
	if err := saveStateJSON(notePath, personalNoteRecord{TrackNote: metadata.TrackNote{Text: "Story", URL: "https://example.test/interview"}, Title: "Track"}); err != nil {
		t.Fatal(err)
	}
	export := filepath.Join(t.TempDir(), "backup.json")
	if err := exportState(export); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(export)
	if err != nil || bytes.Contains(data, []byte(old)) {
		t.Fatalf("backup leaked library path: %v", err)
	}
	setStationImportConfig(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DJ_MORSECODE_MUSIC_DIR", root)
	if err := os.WriteFile(filepath.Join(root, "book.m4b"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := importState(export, strings.NewReader("yes\n"), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	m := model{}.openSavedMoments().openDJNoteLibrary().openNamedQueues("browse")
	if len(m.SavedMoments.Items) != 1 || m.SavedMoments.Items[0].Item.Ref.URI != filepath.Join(root, "book.m4b") ||
		len(m.NoteLibrary.Items) != 1 || m.NoteLibrary.Items[0].Title != "Track" || len(m.NamedQueues.Queues) != 1 {
		t.Fatalf("failed to restore saved collections: %+v %+v %+v", m.SavedMoments.Items, m.NoteLibrary.Items, m.NamedQueues.Queues)
	}
}

func TestSelectiveFeedRefreshConfirmsRemoval(t *testing.T) {
	setStationImportConfig(t)
	before := radio.Stations
	t.Cleanup(func() { radio.Stations = before })
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Add([]radio.Station{{ID: "old", Name: "Old", StreamURL: "https://example.test/old", ImportedFrom: "feed"}}); err != nil {
		t.Fatal(err)
	}
	m := model{FeedImport: stationFeedImport{Open: true, RefreshPlan: &stationFeedRefresh{Catalog: catalog, Origin: "feed", Missing: []string{"old"}, Upserts: []radio.Station{
		{ID: "keep", Name: "Keep", StreamURL: "https://example.test/keep", ImportedFrom: "feed"},
		{ID: "skip", Name: "Skip", StreamURL: "https://example.test/skip", ImportedFrom: "feed"},
	}}}}
	for _, key := range []string{"down", " ", "down", " ", "s"} {
		m = m.updateStationFeedRefresh(key)
	}
	if !m.FeedImport.ConfirmRemovals {
		t.Fatal("missing confirmation")
	}
	m = m.updateStationFeedRefresh("y")
	if _, ok := radio.Find("keep"); !ok {
		t.Fatal("selected row missing")
	}
	for _, id := range []string{"old", "skip"} {
		if _, ok := radio.Find(id); ok {
			t.Fatalf("%s should be absent", id)
		}
	}
}

func TestClassificationReviewAppliesOnlyApprovedField(t *testing.T) {
	current := radio.Station{ID: "stable", Name: "Original", Tags: []string{"old"}, Genre: "Original genre"}
	draft := stationImportDraft{Proposal: radio.StationProposal{Name: "New", Tags: []string{"fresh"}, Genre: "New genre"},
		Evidence: map[string][]radio.FieldEvidence{"tags": {{Value: "fresh", Source: "ICY genre"}, {Value: "unselected", Source: "Homepage"}}}}
	next := (stationClassificationReview{Draft: &draft, Accepted: map[string]bool{"tags": true}}).apply(current)
	if next.ID != current.ID || next.Name != current.Name || next.Genre != current.Genre || !slices.Equal(next.Tags, []string{"fresh"}) ||
		len(next.ClassificationEvidence["tags"]) != 1 {
		t.Fatalf("bad review result: %+v", next)
	}
}

func TestSpeakerFilterKeepsCueTimestampsAndSearch(t *testing.T) {
	m := model{Transcript: transcriptView{Query: "interview", Data: podcast.Transcript{Timed: true, Cues: []podcast.Cue{
		{Start: time.Second, Speaker: "Host", Text: "Introduction"},
		{Start: time.Minute, Speaker: "Guest", Text: "Interview"},
	}}}}
	m = m.updateTranscriptKey(tea.KeyMsg{Type: tea.KeyTab}).updateTranscriptKey(tea.KeyMsg{Type: tea.KeyTab})
	_, _, _, matches := m.transcriptRows()
	if m.Transcript.Speaker != "Guest" || len(matches) != 1 || m.Transcript.cues()[matches[0]].Start != time.Minute {
		t.Fatal("speaker filter lost timestamp or match")
	}
}

func TestLocalLyricOverrideAdjustsAndRestores(t *testing.T) {
	setStationImportConfig(t)
	path := filepath.Join(t.TempDir(), "words.lrc")
	if err := os.WriteFile(path, []byte("[00:01.00]First line\n[00:02.00]Second line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := model{LastTrack: "track"}
	m.Song.Artist, m.Song.Title = "Artist", "Song"
	m = m.openLocalLyricImport()
	m.LocalLyric.Input = path
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeyRight}, listeningToolKey("s")} {
		next, _ := m.updateLocalLyricImport(key)
		m = next.(model)
	}
	if m.LyricsState != lyricsUser || m.Song.Timeline[0].Time != 1250*time.Millisecond {
		t.Fatalf("unexpected import: %+v", m.Song)
	}
	m = m.openLocalLyricImport()
	for _, key := range []tea.KeyMsg{{Type: tea.KeyCtrlR}, listeningToolKey("y")} {
		next, _ := m.updateLocalLyricImport(key)
		m = next.(model)
	}
	if m.LyricsState == lyricsUser || len(m.Song.Timeline) != 0 {
		t.Fatal("override survived removal")
	}
}

func TestBulkMusicLinksClassifiesAndSavesSelected(t *testing.T) {
	setStationImportConfig(t)
	m := model{}.openMusicLinks()
	m.MusicLinks.Batch = musicLinkBatch{Open: true, Input: "https://open.spotify.com/track/1234567890123456789012\nhttps://open.spotify.com/track/1234567890123456789012?si=x\nhttps://music.youtube.com/playlist?list=abc123\nhttps://example.test/"}
	m = m.updateMusicLinkBatch(tea.KeyMsg{Type: tea.KeyEnter})
	rows := m.MusicLinks.Batch.Rows
	if len(rows) != 4 || !rows[0].Selected || !strings.Contains(rows[1].Label, "Duplicate") || !strings.Contains(rows[3].Label, "Unsupported") {
		t.Fatal(rows)
	}
	m.MusicLinks.Batch.Index = 2
	m = m.updateMusicLinkBatch(tea.KeyMsg{Type: tea.KeySpace}).updateMusicLinkBatch(listeningToolKey("s"))
	if len(m.MusicLinks.Links) != 1 || m.MusicLinks.Links[0].provider != "Spotify" {
		t.Fatal("unselected links were saved")
	}
}

func TestAttachSavedCopyKeepsBookmarkTimestamp(t *testing.T) {
	setStationImportConfig(t)
	sink := observation.OpenUserListeningSink()
	track := observation.SavedTrack{Artist: "Artist", Title: "Song", SavedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}
	if err := sink.SaveTrack(track); err != nil {
		t.Fatal(err)
	}
	item := source.MediaItem{Kind: source.MediaTrack, Ref: source.ItemRef{ID: "test", URI: "https://example.test/audio", Source: source.Source{Kind: source.KindManual, URI: "https://example.test"}}}
	m := model{ObservationHistory: sink, LibraryPicker: libraryPicker{Open: true, Matches: true, MatchedTrack: track, Items: []source.MediaItem{item}}}
	m = m.updateLocalLibrary(listeningToolKey("s"))
	reopened := observation.OpenUserListeningSink().SavedTracks()
	if len(reopened) != 1 || reopened[0].Media != item || !reopened[0].SavedAt.Equal(track.SavedAt) || m.LibraryPicker.Open {
		t.Fatalf("saved tracks = %+v", reopened)
	}
}

func TestHistoryExportOmitsStreamAndLibraryPaths(t *testing.T) {
	rows := historyExportRows([]history.Entry{
		{Kind: history.KindStation, StationID: "kqed-radio"},
		{Kind: history.KindMedia, Media: source.MediaItem{Kind: source.MediaTrack, Title: "/private/library/song.flac", Ref: source.ItemRef{URI: "/private/library/song.flac"}}},
		{Kind: history.KindTrack, Title: "=formula", Artist: "Artist"},
	})
	for _, jsonFormat := range []bool{false, true} {
		var out bytes.Buffer
		if err := writeHistoryExport(&out, rows, jsonFormat); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "/private") || !strings.Contains(out.String(), "KQED Radio") {
			t.Fatal(out.String())
		}
		if !jsonFormat && !strings.Contains(out.String(), "'=formula") {
			t.Fatal("unsafe CSV cell")
		}
	}
}

func TestStationRefreshReviewsPublisherLanguageAndCountryIndependently(t *testing.T) {
	evidence := stationLocaleEvidence(homepageClassification([]byte(`<html lang="fr-CA"><head>
<script type="application/ld+json">{"@type":"RadioStation","address":{"addressCountry":"CA"}}</script>
</head></html>`)))
	fields := make(map[string][]radio.FieldEvidence)
	draft := stationImportDraft{Evidence: fields}
	draft.Proposal.Language = suggestRefreshLocale(evidence["language"], fields, "language")
	draft.Proposal.Region = suggestRefreshLocale(evidence["region"], fields, "region")
	before := radio.Station{ID: "stable", Name: "Fixture", Language: "en", Region: "US"}
	for _, tc := range []struct{ field, language, region string }{
		{"language", "fr-CA", "US"}, {"region", "en", "CA"},
	} {
		review := stationClassificationReview{Draft: &draft, Accepted: map[string]bool{tc.field: true}}
		after := review.apply(before)
		if after.ID != before.ID || after.Language != tc.language || after.Region != tc.region ||
			len(after.ClassificationEvidence) != 1 || len(after.ClassificationEvidence[tc.field]) != 1 ||
			after.ClassificationEvidence[tc.field][0].VerifiedOn == "" ||
			len((stationEditor{Before: before, After: after}).changes()) == 0 {
			t.Fatalf("%s review: %+v", tc.field, after)
		}
	}
	conflicting := append(evidence["region"], radio.FieldEvidence{Value: "US"})
	if value := suggestRefreshLocale(conflicting, nil, "region"); value != "" {
		t.Fatalf("conflicting country evidence produced %q", value)
	}
}
