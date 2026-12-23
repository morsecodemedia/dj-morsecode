package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func listeningToolKey(key string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

func TestHealthSearchComparesUnobservedStation(t *testing.T) {
	setStationImportConfig(t)
	m := model{StationHealthOpen: true, Width: 60, Height: 12}
	next, _ := m.updateStationHealth(tea.KeyMsg{Type: tea.KeyTab})
	next, _ = next.(model).updateStationHealth(tea.KeyMsg{Type: tea.KeyTab})
	next, _ = next.(model).updateStationHealth(listeningToolKey("/"))
	next, _ = next.(model).updateStationHealth(listeningToolKey("kqed news"))
	next, _ = next.(model).updateStationHealth(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if got := m.endpointHealthStations(); !slices.Equal(got, []string{"kqed-radio"}) {
		t.Fatalf("search returned %v", got)
	}
	next, _ = m.updateStationHealth(listeningToolKey("e"))
	if e := next.(model).Editor; !e.Compare || e.After.ID != "kqed-radio" {
		t.Fatalf("could not compare an unobserved station: %+v", e)
	}
}

func TestDuplicateReviewRequiresConfirmationAndKeepsFavorite(t *testing.T) {
	setStationImportConfig(t)
	oldStations := radio.Stations
	t.Cleanup(func() { radio.Stations = oldStations })
	radio.Stations = []radio.Station{
		{ID: "a", Name: "Original", StreamURL: "https://example.test/live"},
		{ID: "b", Name: "Backup listing", StreamURL: "https://example.test/live"},
	}
	hidden, err := radio.OpenUserHiddenStations()
	if err != nil {
		t.Fatal(err)
	}
	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if err := favorites.Toggle("b"); err != nil {
		t.Fatal(err)
	}
	m := model{ObservationHistory: observation.OpenUserListeningSink(), HiddenStations: hidden, Favorites: favorites}
	if err := m.ObservationHistory.RecordStation(observation.StationObservation{StationID: "b", Kind: observation.StationTuneConfirmed, ObservedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m = m.openStationDuplicates()
	next, _ := m.updateStationDuplicates("down")
	next, _ = next.(model).updateStationDuplicates("h")
	m = next.(model)
	if m.HiddenStations.Contains("b") || m.DuplicateReview.ConfirmID != "b" {
		t.Fatal("the duplicate was hidden before confirmation")
	}
	next, _ = m.updateStationDuplicates("y")
	hidden, err = radio.OpenUserHiddenStations()
	if err != nil || !hidden.Contains("b") || !favorites.Contains("b") || len(next.(model).ObservationHistory.StationOutcomes()) != 1 || len(radio.Stations) != 2 {
		t.Fatalf("duplicate review lost station state: %v", err)
	}
}

func TestM3UReviewWritesOnlySelectedStations(t *testing.T) {
	setStationImportConfig(t)
	oldStations := radio.Stations
	t.Cleanup(func() { radio.Stations = oldStations })
	path := filepath.Join(t.TempDir(), "stations.m3u")
	if err := os.WriteFile(path, []byte("#EXTM3U\n#EXTINF:-1,Station A\nhttps://example.test/a\n#EXTINF:-1,Station B\nhttps://example.test/b\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := model{}.openStationFeedImport()
	m.FeedImport.Location = path
	next, cmd := m.updateStationFeedImport(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model).receiveStationFeedImport(cmd().(stationFeedImportMsg))
	next, _ = m.updateStationFeedImport(tea.KeyMsg{Type: tea.KeySpace})
	next, _ = next.(model).updateStationFeedImport(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if !m.FeedImport.Review || len(m.FeedImport.selectedStations()) != 1 {
		t.Fatalf("review: %+v", m.FeedImport)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(catalog.Stations(), func(s radio.Station) bool { return s.ID == "station-a" }) {
		t.Fatal("read or review wrote the catalog")
	}
	next, _ = m.updateStationFeedImport(listeningToolKey("s"))
	m = next.(model)
	if _, ok := radio.Find("station-a"); !ok || m.FeedImport.Open {
		t.Fatalf("save failed: %s", m.FeedImport.Status)
	}
	if _, ok := radio.Find("station-b"); ok {
		t.Fatal("unselected station was saved")
	}
}

func TestStructuredStationEvidenceUsesStationObjects(t *testing.T) {
	evidence := homepageClassification([]byte(`<title>Example FM</title>
	<script type="application/ld+json">{"@graph":[{"@type":"Product","genre":"Ignored"},
	{"@type":"RadioStation","description":"Deep focus listening","genre":["Ambient","Downtempo"]}]}</script>`))
	for _, expected := range []stationEvidence{
		{"Homepage JSON-LD genre", "Ambient"}, {"Homepage JSON-LD genre", "Downtempo"},
		{"Homepage JSON-LD description", "Deep focus listening"}, {"Homepage title and description", "Example FM"},
	} {
		if !slices.Contains(evidence, expected) {
			t.Fatalf("missing %+v in %+v", expected, evidence)
		}
	}
	if len(evidence) != 4 {
		t.Fatalf("unexpected non-station evidence: %+v", evidence)
	}
}

func TestDJNoteShortlistDoesNotCombineDifferentRecordings(t *testing.T) {
	now := time.Now()
	first := "15e883d4-a77c-4bc8-aa2b-42209946b42e"
	second := "c7f49e89-1368-4e97-8a59-9829b59e7bb5"
	listens := []observation.RadioTrackListen{
		{RecordingID: first, Artist: "Artist", Title: "Song", PlayedAt: now},
		{RecordingID: second, Artist: "Artist", Title: "Song", PlayedAt: now},
		{RecordingID: first, Artist: "ARTIST", Title: "SONG", PlayedAt: now.Add(time.Second)},
		{Artist: "Other", Title: "Unknown", PlayedAt: now},
		{Artist: " other ", Title: " unknown ", PlayedAt: now.Add(-time.Hour)},
	}
	got := djNoteCandidates(listens)
	if len(got) != 2 || got[0].RecordingID != first || got[0].Plays != 2 || got[1].RecordingID != "" {
		t.Fatalf("shortlist: %+v", got)
	}
}

func TestCompactPlaybackAndTrackContextKeepControls(t *testing.T) {
	m := model{Height: 7, Width: 28, Song: music.Song{Artist: "Artist", Title: "A track"}, LastPlayback: playbackSnapshot{Paused: true}, NowPlaying: "Live"}
	playback := m.renderCompactNowPlaying("Station")
	track := m.renderTrackDetails()
	for _, view := range []string{playback, track} {
		if strings.Count(view, "\n")+1 > m.Height || !strings.Contains(view, "A track") {
			t.Fatalf("compact view: %q", view)
		}
	}
	if !strings.Contains(playback, "Paused") || !strings.Contains(playback, "c controls") || !strings.Contains(track, "esc back") {
		t.Fatalf("lost status or controls: %q / %q", playback, track)
	}
}

func TestPortablePreferencesReviewPreservesNamedSetConflict(t *testing.T) {
	setStationImportConfig(t)
	dir, err := djSetFolder()
	if err != nil {
		t.Fatal(err)
	}
	local := savedDJSet{Name: "First", VibeID: radio.Presets[0].ID, Length: setDurations[0], Stages: [3]int{1, 2, 3}}
	if err := saveStateJSON(filepath.Join(dir, local.filename()), local); err != nil {
		t.Fatal(err)
	}
	conflict, extra := local, local
	conflict.Stages = [3]int{3, 2, 1}
	extra.Name = "Second"
	state := portableState{HiddenStations: []string{"hidden"}, ReducedStations: []string{"reduced"}, DJSets: []savedDJSet{conflict, extra}}
	var preview bytes.Buffer
	plan, err := reviewListeningPreferences(state, &preview)
	if err != nil || len(plan.Sets) != 1 || !strings.Contains(preview.String(), "already exists") {
		t.Fatalf("preview: %s, %v", preview.String(), err)
	}
	if err := plan.save(); err != nil {
		t.Fatal(err)
	}
	if err := plan.save(); err != nil {
		t.Fatal(err)
	}
	var exported portableState
	if err := exportListeningPreferences(&exported); err != nil || !slices.Equal(exported.DJSets, []savedDJSet{local, extra}) ||
		!slices.Equal(exported.HiddenStations, state.HiddenStations) || !slices.Equal(exported.ReducedStations, state.ReducedStations) {
		t.Fatalf("export: %+v, %v", exported, err)
	}
}

func TestDiscoveryRetriesSingleSourceAndKeepsSelection(t *testing.T) {
	m := model{MusicDirectory: t.TempDir(), Discovery: discoveryView{
		Open: true, Request: 15, ExecutedQuery: "example", Index: 1, Pending: 1,
		Sources: []discoverySourceState{{Name: "Radio", Count: 2}, {Name: "Local music", Loading: true}},
		Rows:    []discoveryRow{{Group: "Radio", Station: "a"}, {Group: "Radio", Station: "b"}},
	}}
	m = m.updateDiscoveryResults(discoveryResultsMsg{Request: 15, Source: "Local music", Err: errors.New("offline")})
	next, _ := m.updateDiscoveryKey(listeningToolKey("r"))
	next, _ = next.(model).updateDiscoveryKey(tea.KeyMsg{Type: tea.KeyDown})
	next, cmd := next.(model).updateDiscoveryKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !next.(model).Discovery.Sources[1].Loading {
		t.Fatal("retry was not scheduled")
	}
	m = next.(model).updateDiscoveryResults(cmd().(discoveryResultsMsg))
	if m.Discovery.Index != 1 || len(m.Discovery.Rows) != 2 || m.Discovery.Sources[0].Count != 2 ||
		m.Discovery.Sources[1].Failed || m.Discovery.Pending != 0 {
		t.Fatalf("retry discarded state: %+v", m.Discovery)
	}
}

func TestMediaBookmarksPersistSeparatelyFromResume(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Episode", Ref: source.ItemRef{
		Source: source.Source{Kind: source.KindPodcast, URI: "https://example.test/rss"}, ID: "episode", URI: "https://example.test/audio",
	}}
	m := model{SourceMedia: item, PlayingEntryID: 1, LastPlayback: playbackSnapshot{Valid: true, RootID: 1, Position: time.Minute}}
	m = m.openMediaBookmarks(item)
	save := func(m model, name string) model {
		m = m.updateMediaBookmarks(listeningToolKey("a"))
		m = m.updateMediaBookmarks(listeningToolKey(name))
		return m.updateMediaBookmarks(tea.KeyMsg{Type: tea.KeyEnter})
	}
	m = save(m, "Intro")
	m.LastPlayback.Position = 2 * time.Minute
	m = save(m, "Interview")
	if m.MediaBookmarks.Status != "Moment saved." || m.mediaPosition(item) != 0 {
		t.Fatalf("save touched resume or failed: %+v", m.MediaBookmarks)
	}
	m = model{}.openMediaBookmarks(item)
	if got := m.MediaBookmarks.Items; len(got) != 2 || got[0].Name != "Intro" || got[1].Position != 2*time.Minute {
		t.Fatalf("reopened: %+v", got)
	}
	other := item
	other.Ref.Source.URI = "https://example.test/other-rss"
	if got := (model{}).openMediaBookmarks(other).MediaBookmarks.Items; len(got) != 0 {
		t.Fatalf("moments crossed feeds: %+v", got)
	}
}
