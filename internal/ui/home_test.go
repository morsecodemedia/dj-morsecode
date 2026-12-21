package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
)

func TestHomeRecentListeningFitsPane(t *testing.T) {
	items := []string{"Pick a vibe", "Set a mood", "Choose a genre", "Tune a station", "Favorite stations", "Play something"}
	entries := []history.Entry{
		{Kind: history.KindStation, StationID: "older-station", PlayedAt: time.Unix(1000, 0)},
		{Kind: history.KindTrack, StationID: "z100", Artist: "Artist", Title: strings.Repeat("Long title ", 12), PlayedAt: time.Unix(2000, 0)},
	}
	const footer = "c controls • t tune • e enhancements • i info • q sign off"
	view := RenderIdle(items, entries, 4, 34, 14, footer)
	lines := strings.Split(view, "\n")
	if len(lines) != 14 || !strings.Contains(view, "RECENT LISTENING") ||
		!strings.Contains(view, "› Favorite stations") || !strings.Contains(view, "h history") ||
		!strings.Contains(view, "Artist - Long title") || strings.Contains(view, "older-station") {
		t.Fatalf("unexpected compact Home preview:\n%s", view)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > 34 {
			t.Errorf("line exceeds terminal width: %q", line)
		}
	}
	if view := RenderIdle(items, nil, 0, 72, 24, footer); strings.Contains(view, "RECENT LISTENING") {
		t.Fatal("expected the preview to stay hidden for an empty history")
	}
}
