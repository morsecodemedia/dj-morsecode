package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShareableDiagnosticsRedactProviderAndPathSentinels(t *testing.T) {
	const remote = "fixture-url-secret"
	const filename = "fixture-file-secret"
	const provider = "fixture-provider-error-secret"
	t.Setenv("DJ_MORSECODE_NAVIDROME_API_KEY", provider)
	now := time.Now()
	m := model{CurrentStationID: "https://example.test/?token=" + remote,
		LastPlayback:      playbackSnapshot{Valid: true, Path: "/private/" + filename, Error: provider, Metadata: map[string]string{"title": filename}},
		LyricMatchReason:  "upstream error " + provider,
		RadioLyricsClock:  radioLyricClock{anchorSource: filename, calibrationSource: provider},
		PlaybackIncidents: []playbackIncident{{At: now, Phase: incidentPhase(remote)}, {At: now, Phase: incidentConfirm}},
	}
	report := m.diagnosticReport()
	for _, sentinel := range []string{remote, filename, provider} {
		if strings.Contains(report, sentinel) {
			t.Fatalf("shareable report contains %q", sentinel)
		}
	}
	if !strings.Contains(report, "State valid=true") || !strings.Contains(report, string(incidentConfirm)) {
		t.Fatal("report lost typed playback diagnostics")
	}
}

func TestPrivatePortabilityExcludesCredentialsAndAbsoluteLocalPaths(t *testing.T) {
	setStationImportConfig(t)
	queuePath, _, err := openQueueState()
	if err != nil {
		t.Fatal(err)
	}
	const sentinel = "fixture-private-export-secret"
	local := source.MediaItem{Kind: source.MediaTrack, Title: "Portable fixture",
		Ref:           source.ItemRef{Source: source.Source{Kind: source.KindLocal, URI: t.TempDir() + "/" + sentinel}, ID: "track.flac", URI: "/" + sentinel},
		TranscriptURL: "file:///" + sentinel, ChaptersURL: "https://fixture.test/?token=" + sentinel,
	}
	podcast := source.MediaItem{Kind: source.MediaEpisode, Title: "Private fixture", Ref: source.ItemRef{
		Source: source.Source{Kind: source.KindPodcast, URI: "https://fixture.test/feed"}, ID: "fixture",
		URI: "https://fixture.test/audio?token=" + sentinel,
	}}
	if err := saveStateJSON(queuePath, []source.MediaItem{local, podcast}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "portable.json")
	if err := exportState(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), sentinel) || !strings.Contains(string(data), "track.flac") {
		t.Fatal("portable state exposed a private locator or lost the portable track")
	}
}

func TestPublisherCalendarOmitPrivateLocators(t *testing.T) {
	setStationImportConfig(t)
	const sentinel = "fixture-calendar-secret"
	now := time.Now().Truncate(time.Hour)
	root, err := appConfigPath(".")
	if err != nil {
		t.Fatal(err)
	}
	address := "https://private.example/schedule?secret=" + sentinel
	station := radio.Station{ID: "fixture-private-calendar", Name: "Publisher fixture", StreamURL: "https://fixture.test/" + sentinel,
		Homepage: "https://private.example/" + sentinel, ScheduleURL: address}
	if err := saveStateJSON(filepath.Join(root, "stations.json"), []radio.Station{station}); err != nil {
		t.Fatal(err)
	}
	cache, err := scheduleCachePath(address, true)
	if err != nil {
		t.Fatal(err)
	}
	schedule := cachedRadioSchedule{Checked: now, Data: stationSchedule{Programs: []radioProgram{{
		Title: "Shareable fixture", Description: sentinel, Start: now, End: now.Add(time.Hour),
	}}}}
	if err := saveStateJSON(cache, schedule); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "agenda.ics")
	if err := exportShowAgenda([]string{target, now.Format(time.DateOnly), "day", "radio"}, now); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil || strings.Contains(string(data), sentinel) || !strings.Contains(string(data), "SUMMARY:Shareable fixture") {
		t.Fatalf("unexpected calendar export, %v", err)
	}
}
