package main

import (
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
