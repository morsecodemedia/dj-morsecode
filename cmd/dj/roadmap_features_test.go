package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestHiddenStationPickerAndAutomaticExclusions(t *testing.T) {
	setStationImportConfig(t)
	hidden, err := radio.OpenUserHiddenStations()
	if err != nil {
		t.Fatal(err)
	}
	first := radio.Stations[0]
	m := model{HiddenStations: hidden}
	m = m.updateStationPicker("d")
	if hidden.Contains(first.ID) == false || m.stationPickerItems()[0].ID == first.ID {
		t.Fatal("hidden station remained in the regular picker")
	}
	reopened, err := radio.OpenUserHiddenStations()
	if err != nil {
		t.Fatal(err)
	}
	m.HiddenStations = reopened
	m.HiddenStationsOnly = true
	if stations := m.stationPickerItems(); len(stations) != 1 || stations[0].ID != first.ID ||
		len(m.automaticExclusions()) != 1 {
		t.Fatal("hidden station did not persist or was not excluded")
	}
	m = m.updateStationPicker("d")
	if len(m.stationPickerItems()) != 0 || len(m.automaticExclusions()) != 0 {
		t.Fatal("unhide did not restore the station")
	}
}

func TestFeedRefreshRetainsStationIDAndRequiresApprovalToRemove(t *testing.T) {
	setStationImportConfig(t)
	path := filepath.Join(t.TempDir(), "radio.m3u")
	write := func(playlist string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(playlist), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	write("#EXTM3U\n#EXTINF:-1 tvg-id=\"fixed\",Old Station\nhttps://example.test/old\n#EXTINF:-1,Missing Station\nhttps://example.test/missing\n")
	if err := importStations(path, strings.NewReader("all\n"), &out); err != nil {
		t.Fatal(err)
	}
	write("#EXTM3U\n#EXTINF:-1 tvg-id=\"fixed\",Renamed Station\nhttps://example.test/new\n")
	if err := refreshStations(path, strings.NewReader("s\n"), &out); err != nil {
		t.Fatal(err)
	}
	reopen := func() []radio.Station {
		t.Helper()
		catalog, err := radio.OpenUserCatalog()
		if err != nil {
			t.Fatal(err)
		}
		return catalog.Stations()[len(radio.Stations):]
	}
	stations := reopen()
	if len(stations) != 2 || !strings.Contains(out.String(), "Missing") {
		t.Fatalf("refresh should keep missing stations by default: %+v", stations)
	}
	if err := refreshStations(path, strings.NewReader("p\n"), &out); err != nil {
		t.Fatal(err)
	}
	stations = reopen()
	if len(stations) != 1 || stations[0].ID != "old-station" || stations[0].Name != "Renamed Station" ||
		stations[0].StreamURL != "https://example.test/new" {
		t.Fatalf("refresh did not keep the station identity: %+v", stations)
	}
}

func TestImportWithHomepageExplainsAndSavesCatalogTerms(t *testing.T) {
	setStationImportConfig(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/home" {
			_, _ = w.Write([]byte(`<title>Radio</title><meta content="Ambient, calm music" name="description">`))
			return
		}
		w.Header().Set("Icy-Name", "Fixture Radio")
		w.Header().Set("Icy-Description", "ambient programming")
	}))
	defer server.Close()
	var out bytes.Buffer
	if err := importStationWithHomepage(server.URL+"/stream", server.URL+"/home", strings.NewReader("s\n"), &out); err != nil {
		t.Fatal(err)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	station := stations[len(stations)-1]
	if len(station.Tags) == 0 || len(station.Moods) == 0 || station.Energy != 0 || station.Homepage != server.URL+"/home" ||
		!strings.Contains(out.String(), "Homepage title and description") {
		t.Fatalf("unexpected proposal or saved station: %+v\n%s", station, &out)
	}
}

func fixtureLoadPlayer(t *testing.T) *player.Player {
	t.Helper()
	dir, err := os.MkdirTemp("", "dj-load-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "ipc")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		decoder, encoder := json.NewDecoder(conn), json.NewEncoder(conn)
		id := 0
		for {
			var request struct {
				ID int `json:"request_id"`
			}
			if decoder.Decode(&request) != nil {
				return
			}
			id++
			if encoder.Encode(map[string]any{"request_id": request.ID, "error": "success", "data": map[string]int{"playlist_entry_id": id}}) != nil {
				return
			}
		}
	}()
	playback, err := player.New(socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = playback.Close(); <-done })
	return playback
}

func TestBackupEndpointsShareOneStationTuneOutcome(t *testing.T) {
	for _, recovered := range []bool{true, false} {
		t.Run(map[bool]string{true: "recovered", false: "exhausted"}[recovered], func(t *testing.T) {
			sink := observation.NewMemorySink()
			m := model{Player: fixtureLoadPlayer(t), ObservationService: observation.NewService(observation.NewRecorder(), sink)}
			m, ok := m.loadStation(radio.Station{ID: "fixture", StreamURL: "https://example.test/primary", BackupURLs: []string{"https://example.test/backup"}})
			if !ok {
				t.Fatal("could not request primary endpoint")
			}
			now := m.PendingSince.Add(stationTuneGracePeriod)
			m, _ = m.reconcilePlayback(playbackSnapshot{Valid: true, IsIdle: true}, now)
			if m.PendingEntryID != 2 || len(sink.Stations()) != 1 {
				t.Fatalf("backup should be pending in the same attempt: %+v", sink.Stations())
			}
			snapshot := playbackSnapshot{Valid: true, IsIdle: true}
			want := observation.StationTuneFailed
			if recovered {
				want = observation.StationTuneConfirmed
				snapshot = playbackSnapshot{Valid: true, RootID: 2, Path: "https://example.test/backup"}
			}
			m, _ = m.reconcilePlayback(snapshot, now.Add(stationTuneGracePeriod))
			if outcomes := sink.Stations(); len(outcomes) != 2 || outcomes[1].Kind != want || m.PendingEntryID != 0 {
				t.Fatalf("wanted one terminal station outcome %q, got %+v", want, outcomes)
			}
		})
	}
}

func TestHistoryDetailsReplayAndSessionCounts(t *testing.T) {
	setStationImportConfig(t)
	store := observation.OpenUserListeningSink()
	store.SessionID = "test-session"
	item := source.MediaItem{Kind: source.MediaVideo, Ref: source.ItemRef{
		Source: source.Source{Kind: source.KindYouTube}, ID: "media", URI: "https://example.test/media",
	}}
	if err := store.RecordMedia(observation.MediaObservation{Item: item, ObservedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m := model{Player: fixtureLoadPlayer(t), ObservationHistory: observation.OpenUserListeningSink(), ListeningHistoryOpen: true}
	if sessions := m.sessionSummaries(); len(sessions) != 1 || sessions[0].Media != 1 {
		t.Fatalf("expected session tally after reopen: %+v", sessions)
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.HistoryDetail == nil || m.HistoryDetail.Kind != history.KindMedia || !strings.Contains(m.View(), "r replay media") {
		t.Fatal("missing history detail or replay action")
	}
	m = m.playHistoryDetail(false)
	if m.HistoryDetail != nil || m.ListeningHistoryOpen || m.PendingMedia.Ref.ID != "media" {
		t.Fatal("replay did not enter ordinary media playback")
	}
}

func TestRemoteFeedResolvesRelativeStreamsAndPreservesItsOrigin(t *testing.T) {
	setStationImportConfig(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/catalog/stations.m3u", http.StatusFound)
	})
	mux.HandleFunc("/catalog/stations.m3u", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:-1 tvg-id=\"remote-id\",Remote Radio\n../stream\n"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	location := server.URL + "/feed"
	var out bytes.Buffer
	if err := refreshStations(location, strings.NewReader("s\n"), &out); err != nil {
		t.Fatal(err)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	station := stations[len(stations)-1]
	if station.StreamURL != server.URL+"/stream" || station.ImportedFrom != location || station.FeedItemID != "remote-id" {
		t.Fatalf("unexpected remote station: %+v", station)
	}
}
