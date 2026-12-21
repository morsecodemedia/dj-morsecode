package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func RenderStationHealth(warnings []radio.StationHealthWarning, width int, status string) string {
	if width <= 0 {
		width = 72
	}

	var s strings.Builder
	s.WriteString(Divider(width) + "\n\n")
	s.WriteString(Center(Header.Render("STATION HEALTH"), width) + "\n\n")
	s.WriteString(Divider(width) + "\n\n")

	if len(warnings) == 0 {
		message := fmt.Sprintf("No stations with %d consecutive failed tunes.", radio.StationHealthWarningThreshold)
		s.WriteString(Artist.Render(ansi.Truncate(message, width, "…")) + "\n")
	}
	for _, warning := range warnings {
		name := warning.StationID
		if station, ok := radio.Find(warning.StationID); ok {
			name = station.Name
		}
		line := fmt.Sprintf("%s • %d failed tunes • last %s", name, warning.Failures, warning.LastFailure.Local().Format("2006-01-02 15:04"))
		s.WriteString(Artist.Render(ansi.Truncate(line, width, "…")) + "\n")
	}

	if status != "" {
		s.WriteString(Footer.Render(ansi.Truncate(status, width, "…")) + "\n")
	}
	s.WriteString(Center(Footer.Render(ansi.Truncate("↑/↓ or j/k to scroll • s or esc to return", width, "…")), width))
	return s.String()
}
