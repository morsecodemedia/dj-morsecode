package main

import (
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/applemusic"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestStationEditorReviewsAndPreservesIdentity(t *testing.T) {
	setStationImportConfig(t)
	before := slices.Clone(radio.Stations)
	t.Cleanup(func() { radio.Stations = before })
	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if err := favorites.Toggle("z100"); err != nil {
		t.Fatal(err)
	}
	m := model{}.openStationEditor("z100")
	if m.Editor.Catalog == nil {
		t.Fatal(m.PlaybackStatus)
	}
	m.Editor.Field, m.Editor.Input = "n", "Edited Station"
	m = m.updateStationEditor(tea.KeyMsg{Type: tea.KeyEnter})
	m = m.updateStationEditor(tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.renderStationEditor(), "+ Edited Station") {
		t.Fatal("missing reviewed change")
	}
	if _, err := os.Stat(m.Editor.Catalog.Path()); !os.IsNotExist(err) {
		t.Fatal("catalog changed before save")
	}
	m = m.updateStationEditor(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if m.Editor.Catalog != nil {
		t.Fatal(m.Editor.Status)
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	station := catalog.Stations()[slices.IndexFunc(catalog.Stations(), func(s radio.Station) bool { return s.ID == "z100" })]
	if station.Name != "Edited Station" || station.StreamURL == "" || !favorites.Contains(station.ID) {
		t.Fatalf("edit did not preserve identity and stream: %+v", station)
	}
}

func TestHomepageCandidatesAndOptionalEvidence(t *testing.T) {
	homepage, _ := url.Parse("https://example.org/listen/page")
	results, err := homepageStationLinks([]byte(`<title>Example FM</title>
		<a href="../listen.m3u">Playlist</a><a href="../listen.m3u#duplicate">Again</a>
		<audio><source src="/live"><a href="/instructions">Help</a></audio>
		<a href="https://user:password@example.org/stream.mp3">Credential-bearing</a>
		<strong>https://example.org/published.mp3</strong>
		<script>var live = "/private.mp3";</script>`), homepage)
	if err != nil || len(results) != 3 || results[0].URL != "https://example.org/listen.m3u" ||
		results[1].URL != "https://example.org/live" || results[1].Name != "Example FM" || results[0].Origin != homepage.String() {
		t.Fatalf("incorrect homepage links: %+v, %v", results, err)
	}
	headers := http.Header{"Icy-Br": {"96"}, "Content-Type": {"audio/aac"}}
	draft := stationImportDraft{Proposal: radio.StationProposal{StreamURL: results[1].URL}, Metadata: suggestStationMetadata("", headers, nil)}
	if len(draft.Proposal.EndpointMetadata) != 0 {
		t.Fatal("metadata accepted before review")
	}
	draft.toggleMetadata("l")
	if draft.Proposal.EndpointMetadata[draft.Proposal.StreamURL].BitrateKbps != 0 {
		t.Fatal("codec approval also accepted bitrate")
	}
	draft.toggleMetadata("i")
	if got := draft.Proposal.EndpointMetadata[draft.Proposal.StreamURL]; got.Codec != "aac" || got.BitrateKbps != 96 {
		t.Fatalf("accepted metadata = %+v", got)
	}
	if len(draft.reviewedFields()["codec"]) != 1 {
		t.Fatal("missing endpoint provenance")
	}
}

func TestLocalSourceSearchDoesNotScheduleRemoteProviders(t *testing.T) {
	client, err := applemusic.New("fixture-token", "us")
	if err != nil {
		t.Fatal(err)
	}
	m := model{AppleMusic: client, Discovery: discoveryView{Open: true, Editing: true, Query: "radio"}}
	next, _ := m.updateDiscoveryKey(tea.KeyMsg{Type: tea.KeyTab})
	filtered, command := next.(model).searchDiscovery()
	if command != nil || filtered.(model).Discovery.Scope != "Local only" || filtered.(model).Discovery.Pending != 0 {
		t.Fatal("local scope started a remote query")
	}
}

func TestDJSetPresetSurvivesReopen(t *testing.T) {
	setStationImportConfig(t)
	m := model{DJSet: djSet{Open: true, Vibe: 1, Duration: 1, Stages: [3]int{3, 4, 2}, Naming: true, Name: "Evening set"}}
	m = m.updateDJSetView(tea.KeyMsg{Type: tea.KeyEnter})
	if m.DJSet.Naming {
		t.Fatal(m.PlaybackStatus)
	}
	m = model{DJSet: djSet{Open: true}}
	m = m.updateDJSetView(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	m = m.updateDJSetView(tea.KeyMsg{Type: tea.KeyEnter})
	if m.DJSet.Duration != 1 || m.DJSet.Vibe != 1 || m.DJSet.Stages != [3]int{3, 4, 2} {
		t.Fatalf("restored set: %+v", m.DJSet)
	}
}

func TestLessLikeThisSurvivesReopenAndLowersWeight(t *testing.T) {
	setStationImportConfig(t)
	marks, err := radio.OpenUserReducedStations()
	if err != nil {
		t.Fatal(err)
	}
	m := model{ReducedStations: marks}.toggleStationFeedback("z100")
	if !m.ReducedStations.Contains("z100") {
		t.Fatal(m.PlaybackStatus)
	}
	reopened, err := radio.OpenUserReducedStations()
	if err != nil {
		t.Fatal(err)
	}
	p := buildStationPreferences(nil, nil)
	station := radio.Station{ID: "z100"}
	normal, _ := p.weight(station)
	p.reduced = reopened
	lower, reasons := p.weight(station)
	if lower >= normal || lower <= 0 || len(reasons) == 0 {
		t.Fatalf("reduced weight=%d, normal=%d", lower, normal)
	}
	m = model{ReducedStations: reopened}.toggleStationFeedback("z100")
	if m.ReducedStations.Contains("z100") {
		t.Fatal("feedback could not be reversed")
	}
}

func TestQueueKeepsSelectionAndControlsInShortPane(t *testing.T) {
	m := model{Width: 28, Height: 9, MediaQueueIndex: 7, PlaybackStatus: "Example status"}
	for _, name := range []string{"One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"} {
		m.MediaQueue = append(m.MediaQueue, source.MediaItem{Ref: source.ItemRef{Name: name}})
	}
	view := m.renderMediaQueue()
	if !strings.Contains(view, "▶ 8. Eight") || !strings.Contains(view, "esc back") || !strings.Contains(view, "Example status") ||
		len(strings.Split(view, "\n")) > m.Height {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > m.Width {
			t.Fatalf("wide line: %q", line)
		}
	}
}
