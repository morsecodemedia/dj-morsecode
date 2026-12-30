package main

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

var diagnosticURL = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)
var credentialField = regexp.MustCompile(`(?i)\b(authorization|api[-_]?key|access[-_]?token|password|passwd|secret|token)\s*[:=]\s*(?:bearer\s+)?[^\s,;]+`)

func safeDiagnostic(text string) string {
	text = credentialField.ReplaceAllString(text, "$1=[redacted]")
	for _, key := range []string{"DJ_MORSECODE_NAVIDROME_API_KEY", "DJ_MORSECODE_JELLYFIN_PASSWORD", "LASTFM_API_KEY"} {
		if secret := os.Getenv(key); secret != "" {
			text = strings.ReplaceAll(text, secret, "[redacted]")
			text = strings.ReplaceAll(text, url.QueryEscape(secret), "[redacted]")
		}
	}
	return ui.PlainLine(diagnosticURL.ReplaceAllString(text, "[remote URL]"))
}

// The exported report intentionally selects typed fields. Free-form metadata,
// error messages, command arguments, and paths are omitted from the report.
func (m model) diagnosticReport() string {
	snapshot := m.LastPlayback
	version := "development"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
	report := fmt.Sprintf("DJ MorseCode %s\nPlatform %s/%s\nGo %s\nState valid=%t idle=%t paused=%t muted=%t\nPlayback position %s of %s\nTrack metadata present=%t\nStation active=%t pending=%t\nMedia active=%t pending=%t\nQueue upcoming=%d skipped=%d\nHistory storage error=%t\n",
		version, runtime.GOOS, runtime.GOARCH, runtime.Version(),
		snapshot.Valid, snapshot.IsIdle, snapshot.Paused, snapshot.Muted, snapshot.Position.Round(time.Second), snapshot.Duration.Round(time.Second),
		len(snapshot.Metadata) > 0, m.CurrentStationID != "", m.PendingStationID != "", m.SourceMedia.Valid(), m.PendingMedia.Valid(), len(m.MediaQueue), len(m.SkippedMedia),
		m.ObservationHistory != nil && m.ObservationHistory.Err() != nil)
	if m.CurrentStationID != "" {
		report += fmt.Sprintf("Radio lyric clock anchored=%t calibrated=%t elapsed=%s correction=%s timed=%t provisional=%t\n",
			m.RadioLyricsClock.anchored, m.RadioLyricsClock.calibrated, m.playbackPosition().Round(time.Second),
			m.RadioLyricsClock.correction, len(m.playbackLyricsSong().Timeline) > 0, m.RadioLyricsProvisional)
		report += fmt.Sprintf("Radio lyric source %s; timing anchor %s; match %s\n",
			m.LyricsState.String(), m.RadioLyricsClock.anchorSource, m.radioLyricMatchStatus())
		report += "Radio lyric timing " + m.radioLyricTimingStatus(time.Now()) + "\n"
		if m.RadioLyricsClock.publisherCompared {
			gap := m.RadioLyricsClock.publisherGap
			report += fmt.Sprintf("Radio lyric anchor gap %s · observed boundary retained", gap.Round(time.Millisecond))
			if gap > 2*time.Second {
				report += " · timing disagreement"
			}
			report += "\n"
		}

		report += "Lyric calibration source " + m.RadioLyricsClock.calibrationSource + "\n"
		if m.LyricMatchReason != "" {
			report += "Radio lyric lookup " + m.LyricMatchReason + "\n"
		}
		if m.LyricProviderRecordID > 0 {
			report += fmt.Sprintf("LRCLIB record %d\n", m.LyricProviderRecordID)
		}

	}
	if rows := m.playbackIncidentRows(); len(rows) > 0 {
		report += strings.Join(rows, "\n") + "\n"
	}
	return report
}

func (m model) saveDiagnosticReport() model {
	f, err := os.CreateTemp("", "dj-morsecode-diagnostics-*.txt")
	if err != nil {
		m.PlaybackStatus = "Could not create diagnostics report."
		return m
	}
	_, writeErr := f.WriteString(m.diagnosticReport())
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(f.Name())
		m.PlaybackStatus = "Could not save diagnostics report."
	} else {
		m.PlaybackStatus = "Saved copyable report to " + f.Name()
	}
	return m
}
