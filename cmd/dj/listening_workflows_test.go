package main

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestMusicLinkFilterRenameAndContextSearch(t *testing.T) {
	setStationImportConfig(t)
	dir, err := musicLinksDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ URL, label string }{
		{"https://open.spotify.com/track/1234567890123456789012", "Morning set"},
		{"https://music.youtube.com/playlist?list=abcde", "Morning playlist"},
	} {
		link, err := parseMusicLink(item.URL)
		if err != nil {
			t.Fatal(err)
		}
		link.Label = item.label
		if err := saveStateJSON(filepath.Join(dir, link.filename()), link); err != nil {
			t.Fatal(err)
		}
	}
	m := model{}.openMusicLinks()
	m.MusicLinks.Provider = 2
	m.MusicLinks.Kind = 3
	m.MusicLinks.Query = "morning"
	if got := m.MusicLinks.filtered(); len(got) != 1 || got[0].provider != "YouTube Music" {
		t.Fatalf("results = %+v", got)
	}
	next, _ := m.updateMusicLinks(listeningToolKey("r"))
	m = next.(model)
	m.MusicLinks.Input = "Evening playlist"
	next, _ = m.updateMusicLinks(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if len(m.MusicLinks.filtered()) != 0 || !slices.ContainsFunc(m.MusicLinks.Links, func(link musicLink) bool { return link.Label == "Evening playlist" }) {
		t.Fatalf("renamed link = %+v", m.MusicLinks)
	}
	m = m.openTrackBrowserSearch("A / B", "Artist & Song")
	if !strings.Contains(m.renderMusicLinks(), "Artist & Song") {
		t.Fatalf("missing query preview: %s", m.renderMusicLinks())
	}
	next, _ = m.updateMusicLinks(tea.KeyMsg{Type: tea.KeyTab})
	next, cmd := next.(model).updateMusicLinks(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || next.(model).MusicLinks.Open || next.(model).PendingEntryID != 0 {
		t.Fatal("search did not return to its context")
	}
	query := m.MusicLinks.Input
	youtube, err := url.Parse(musicBrowserSearchURL(1, query))
	if err != nil || youtube.Hostname() != "music.youtube.com" || youtube.Query().Get("q") != query {
		t.Fatalf("YouTube Music search: %v %v", youtube, err)
	}
	spotify, err := url.Parse(musicBrowserSearchURL(0, query))
	if err != nil || spotify.Hostname() != "open.spotify.com" || spotify.Path != "/search/"+query || !strings.Contains(spotify.EscapedPath(), "%2F") {
		t.Fatalf("Spotify search: %v %v", spotify, err)
	}
}

func TestStationFeedRefreshRequiresReviewAndKeepsMissingByDefault(t *testing.T) {
	setStationImportConfig(t)
	original := radio.Stations
	t.Cleanup(func() { radio.Stations = original })
	path := filepath.Join(t.TempDir(), "stations.m3u")
	content := "#EXTM3U\n#EXTINF:-1,Example\nhttps://example.test/new\n#EXTINF:-1,Added\nhttps://example.test/added\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Add([]radio.Station{
		{ID: "stable-id", Name: "Example", StreamURL: "https://example.test/old", ImportedFrom: path},
		{ID: "missing", Name: "Previous", StreamURL: "https://example.test/previous", ImportedFrom: path},
	}); err != nil {
		t.Fatal(err)
	}
	radio.Stations = catalog.Stations()
	m := model{}.openStationFeedImport()
	next, _ := m.updateStationFeedImport(tea.KeyMsg{Type: tea.KeyCtrlR})
	next, cmd := next.(model).updateStationFeedImport(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model).receiveStationFeedImport(cmd().(stationFeedImportMsg))
	plan := m.FeedImport.RefreshPlan
	if plan == nil || len(plan.Upserts) != 2 || !slices.Equal(plan.Missing, []string{"missing"}) ||
		!strings.Contains(m.renderStationFeedImport(), "stable-id") {
		t.Fatalf("refresh review = %+v", plan)
	}
	station, _ := radio.Find("stable-id")
	if station.StreamURL != "https://example.test/old" {
		t.Fatal("review modified station")
	}
	m = m.updateStationFeedRefresh("s")
	station, _ = radio.Find("stable-id")
	if _, ok := radio.Find("missing"); !ok || station.StreamURL != "https://example.test/new" || m.FeedImport.Open {
		t.Fatalf("unexpected save: %+v", m.FeedImport)
	}
}

func TestCatalogTransferReviewsConflictAndPreservesFields(t *testing.T) {
	setStationImportConfig(t)
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	station := radio.Station{
		ID: "custom", Name: "Custom Station", StreamURL: "https://example.test/a",
		BackupURLs: []string{"https://example.test/b"}, Tags: []string{"ambient"},
		ImportedFrom: "https://example.test/feed.m3u", FeedItemID: "feed-item",
		ClassificationEvidence: map[string][]radio.FieldEvidence{"tags": {{Value: "ambient", Source: "Publisher"}}},
	}
	if err := catalog.Add([]radio.Station{station}); err != nil {
		t.Fatal(err)
	}
	export := filepath.Join(t.TempDir(), "catalog.json")
	if err := exportCatalog(export); err != nil {
		t.Fatal(err)
	}
	changed := station
	changed.BackupURLs = nil
	changed.Name = "Local change"
	if err := catalog.MergeStations([]radio.Station{changed}); err != nil {
		t.Fatal(err)
	}
	var review bytes.Buffer
	if err := importCatalog(export, strings.NewReader("\n"), &review); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.String(), "Local change") || !strings.Contains(review.String(), "backup_urls") {
		t.Fatalf("review = %q", review.String())
	}
	onDisk, _ := radio.OpenUserCatalog()
	if got := onDisk.ManagedStations(); len(got) != 1 || got[0].Name != changed.Name {
		t.Fatal("cancel modified catalog")
	}
	if err := importCatalog(export, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	onDisk, _ = radio.OpenUserCatalog()
	got := onDisk.ManagedStations()
	if len(got) != 1 || got[0].ID != station.ID || !slices.Equal(got[0].BackupURLs, station.BackupURLs) ||
		got[0].ImportedFrom != station.ImportedFrom || got[0].ClassificationEvidence["tags"][0].Source != "Publisher" {
		t.Fatalf("restored = %+v", got)
	}
}

type recordingEvidenceMatcher struct{}

func (recordingEvidenceMatcher) Enrich(_ context.Context, item metadata.PlaybackItem) (metadata.EnrichmentMatch, metadata.MatchStatus, error) {
	if item.Title == "Unknown" {
		return metadata.EnrichmentMatch{}, metadata.MatchAmbiguous, nil
	}
	return metadata.EnrichmentMatch{Track: metadata.CanonicalTrack{Title: item.Title, Artist: item.Artist,
		Identifiers: []metadata.Identifier{{Scheme: metadata.IdentifierMusicBrainz, Value: "15e883d4-a77c-4bc8-aa2b-42209946b42e"}}}}, metadata.MatchAccepted, nil
}

type recordingEvidenceTagger struct{}

func (recordingEvidenceTagger) Contextualize(context.Context, metadata.CanonicalTrack) (metadata.TrackContext, bool, error) {
	return metadata.TrackContext{Tags: []metadata.ContextTag{{Name: "ambient", TrackCount: 2}, {Name: "artist-only", ArtistCount: 1}}}, true, nil
}

func TestStationRecordingEvidenceRequiresConfirmedRecordingAndTrackTags(t *testing.T) {
	var report bytes.Buffer
	evidence := stationRecordingEvidence(t.Context(), []stationTrackSample{
		{Title: "Unknown", Artist: "One"}, {Title: "Confirmed", Artist: "Two"},
	}, recordingEvidenceMatcher{}, recordingEvidenceTagger{}, &report)
	if len(evidence) != 1 || evidence[0].text != "ambient" || !strings.Contains(evidence[0].source, "musicbrainz.org/recording/") ||
		!strings.Contains(report.String(), "No confirmed recording") {
		t.Fatalf("evidence: %+v, report: %s", evidence, report.String())
	}
}

func TestPersonalDJNoteSavesReviewedRecordingOnly(t *testing.T) {
	setStationImportConfig(t)
	match, _, _ := (recordingEvidenceMatcher{}).Enrich(t.Context(), metadata.PlaybackItem{Artist: "Artist", Title: "Title"})
	id := musicBrainzRecordingID(match.Track)
	m := model{EnrichmentMatch: match, EnrichmentStatus: metadata.MatchAccepted, TrackDetailsOpen: true}.openPersonalDJNote()
	m.PersonalNoteEditor.Text = "A sourced story"
	m = m.updatePersonalDJNote(tea.KeyMsg{Type: tea.KeyEnter})
	m.PersonalNoteEditor.URL = "https://example.test/interview"
	m = m.updatePersonalDJNote(tea.KeyMsg{Type: tea.KeyEnter})
	before, err := loadPersonalDJNote(id)
	if err != nil || before.Text != "" || !strings.Contains(m.renderPersonalDJNote(), "A sourced story") {
		t.Fatalf("review state: %+v %v", before, err)
	}
	m = m.updatePersonalDJNote(listeningToolKey("s"))
	saved, err := loadPersonalDJNote(id)
	if err != nil || saved.Text != "A sourced story" || saved.URL != "https://example.test/interview" || m.PersonalNoteEditor.Step != "" {
		t.Fatalf("saved note = %+v %v", saved, err)
	}
}

func TestTranscriptMomentAppearsInReopenedLibrary(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Episode", Artist: "Example Show",
		Ref: source.ItemRef{ID: "episode", URI: "https://example.test/audio", Source: source.Source{Kind: source.KindPodcast, URI: "https://example.test/feed"}}}
	m := model{SourceMedia: item, PlayingEntryID: 5, Transcript: transcriptView{
		Open: true, RootID: 5, Query: "Guest", Match: 1, Data: podcast.Transcript{Timed: true, Cues: []podcast.Cue{
			{Start: time.Minute, Text: "Guest introduction"},
			{Start: 2 * time.Minute, Text: "Guest interview"},
		}},
	}}
	m = m.bookmarkTranscriptCue()
	if v := m.MediaBookmarks; !v.Naming || v.Name != "Guest interview" || v.Position != 2*time.Minute {
		t.Fatalf("bookmark draft = %+v", v)
	}
	m = m.updateMediaBookmarks(tea.KeyMsg{Type: tea.KeyEnter})
	if m.PendingEntryID != 0 || m.PlayingEntryID != 5 {
		t.Fatal("bookmarking affected playback")
	}
	reopened := model{}.openSavedMoments()
	reopened.SavedMoments.Query = "show interview"
	if got := reopened.SavedMoments.filtered(); len(got) != 1 || got[0].Position != 2*time.Minute || got[0].Item.Ref != item.Ref {
		t.Fatalf("reopened moments: %+v", got)
	}
}

func TestNamedQueuePreviewSkipsUnavailableAndKeepsUpcomingUntilApproved(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaTrack, Title: "Available", Ref: source.ItemRef{
		ID: "present", URI: "https://example.test/present", Source: source.Source{Kind: source.KindManual, URI: "https://example.test"},
	}}
	missing := source.MediaItem{Kind: source.MediaTrack, Title: "Missing", Ref: source.ItemRef{
		ID: "missing.wav", URI: "/missing.wav", Source: source.Source{Kind: source.KindLocal, URI: "/missing"},
	}}
	m := model{MediaQueue: []source.MediaItem{item, missing}}.openNamedQueues("name")
	m.NamedQueues.Name = "Evening mix"
	m = m.updateNamedQueues(tea.KeyMsg{Type: tea.KeyEnter})
	m.MediaQueue = []source.MediaItem{missing}
	m = m.openNamedQueues("browse").updateNamedQueues(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.NamedQueues.Reviewed) != 1 || !strings.Contains(m.renderNamedQueues(), "Unavailable") || len(m.MediaQueue) != 1 {
		t.Fatalf("review: %+v", m.NamedQueues)
	}
	m = m.updateNamedQueues(listeningToolKey("r"))
	if !slices.Equal(m.MediaQueue, []source.MediaItem{item}) {
		t.Fatalf("loaded queue = %+v", m.MediaQueue)
	}
}

func TestDJSetCheckpointResumesElapsedStageAfterRestart(t *testing.T) {
	setStationImportConfig(t)
	path, _, err := openDJSetProgress()
	if err != nil {
		t.Fatal(err)
	}
	var station radio.Station
	var index int
	for i, preset := range radio.Presets {
		if j := slices.IndexFunc(radio.Stations, radio.VibeIntent(preset).Criteria.Matches); j >= 0 {
			index, station = i, radio.Stations[j]
			break
		}
	}
	if station.ID == "" {
		t.Fatal("missing station fixture")
	}
	now := time.Now()
	intent := radio.VibeIntent(radio.Presets[index])
	m := model{DJSetProgressPath: path, ActiveIntent: intent, CurrentStationID: station.ID,
		DJSet: djSet{Vibe: index, Phase: 1, Intent: intent, Started: now.Add(-7 * time.Minute), Stages: [3]int{1, 3, 2}}}
	m = m.saveDJSetProgress(now, true)
	path, saved, err := openDJSetProgress()
	if err != nil || saved.Elapsed != 7*time.Minute || saved.StationID != station.ID || saved.Phase != 1 {
		t.Fatalf("saved set: %+v, %v", saved, err)
	}
	restored := model{DJSetProgressPath: path, Player: fixtureLoadPlayer(t), SavedDJSetProgress: saved}
	if restored.DJSet.active() || restored.PendingEntryID != 0 {
		t.Fatal("reopening auto-started a DJ Set")
	}
	tomorrow := now.Add(24 * time.Hour)
	restored = restored.resumeDJSet(tomorrow)
	if restored.PendingStationID != station.ID || restored.DJSet.Phase != 1 ||
		tomorrow.Sub(restored.DJSet.Started) != 7*time.Minute || restored.DJSet.Stages != [3]int{1, 3, 2} {
		t.Fatalf("resumed set: %+v, %s", restored.DJSet, restored.PlaybackStatus)
	}
	restored = restored.cancelActiveDJSet()
	if _, saved, err := openDJSetProgress(); err != nil || saved.valid() {
		t.Fatalf("stopped set remained resumable: %+v, %v", saved, err)
	}
}
