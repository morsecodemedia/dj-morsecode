package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const recentListeningLimit = 3

func RenderIdle(
	items []string,
	historyEntries []history.Entry,
	selected, width, height int,
	footer string,
) string {
	if width <= 0 {
		width = 72
	}
	if height <= 0 {
		height = 24
	}
	if selected < 0 || selected >= len(items) {
		selected = 0
	}

	lines := []string{
		Center(Header.Render(ansi.Truncate("DJ MORSECODE", width, "…")), width),
	}
	if height >= len(items)+6 {
		lines = append(lines, Center(Section.Render(ansi.Truncate("○ STANDING BY", width, "…")), width))
	}
	if height >= 18 {
		lines = append(lines, "")
	}

	var footerLines []string
	if footer != "" {
		if height >= 16 {
			footerLines = append(footerLines, Divider(width))
		}
		controlLines := strings.Split(renderFooter(footer, width), "\n")
		if width < 32 && footer == "c controls • t tune • e enhancements • i info • q sign off" {
			controlLines = ControlLines("c controls • t tune • e extras • i info • q quit", width)
			for i, line := range controlLines {
				controlLines[i] = Center(Footer.Render(line), width)
			}
		}
		for _, line := range controlLines {
			footerLines = append(footerLines, ansi.Truncate(line, width, "…"))
		}
	}
	footerLines = footerLines[:min(len(footerLines), max(0, height-len(lines)-2))]

	reserve := 0
	if len(historyEntries) > 0 && height >= 18 {
		reserve = 1 + min(recentListeningLimit, len(historyEntries))
	}
	visible := min(len(items), max(1, height-len(lines)-len(footerLines)-1-reserve))
	start := min(max(0, selected-visible/2), len(items)-visible)
	for i, item := range items[start : start+visible] {
		prefix := "  "
		style := Artist
		if start+i == selected {
			prefix = "› "
			style = Title
		}
		lines = append(lines, Center(style.Render(ansi.Truncate(prefix+item, width, "…")), width))
	}

	navigation := "↑/↓ or j/k to move • enter to select • h history • H customize"
	if width < ansi.StringWidth(navigation) {
		navigation = "↑/↓ or j/k to move • enter to select • h history"
	}
	if width < ansi.StringWidth(navigation) {
		navigation = "↑/↓ move • enter • h history"
	}
	if width < ansi.StringWidth(navigation) {
		navigation = "↑/↓ • ↵ • h history"
	}
	lines = append(lines, Center(Subtitle.Render(ansi.Truncate(navigation, width, "…")), width))

	availableRows := height - len(lines) - len(footerLines)
	// Reserve a line for the heading and show the newest entries first.
	recent := make([]string, 0, recentListeningLimit)
	for i := len(historyEntries) - 1; i >= 0 && len(recent) < min(recentListeningLimit, availableRows-1); i-- {
		entry := historyEntries[i]
		label := strings.Join(strings.Fields(ListeningEntryLabel(entry)), " ")
		if label == "" {
			continue
		}
		if width >= 40 {
			label = entry.PlayedAt.Local().Format("Jan 2 15:04") + "  " + label
		}
		recent = append(recent, Artist.Render(ansi.Truncate(label, width, "…")))
	}
	if len(recent) > 0 {
		if availableRows > len(recent)+1 {
			lines = append(lines, "")
		}
		lines = append(lines, Section.Render(ansi.Truncate("RECENT LISTENING", width, "…")))
		lines = append(lines, recent...)
	}

	return strings.Join(append(lines, footerLines...), "\n")
}

func ListeningEntryLabel(entry history.Entry) string {
	switch entry.Kind {
	case history.KindStation, history.KindTrack:
		stationName := entry.StationID
		if station, ok := radio.Find(entry.StationID); ok {
			stationName = station.Name
		}
		if entry.Kind == history.KindTrack {
			return entry.Artist + " - " + entry.Title + " • " + stationName
		}
		return stationName

	case history.KindMedia:
		if entry.Media.Ref.Source.Kind == source.KindLocal && entry.Media.Title != "" {
			if entry.Media.Artist != "" {
				return entry.Media.Artist + " - " + entry.Media.Title
			}
			return entry.Media.Title
		}
		if entry.Media.Ref.Name != "" {
			return entry.Media.Ref.Name
		}
		if entry.Media.Artist != "" && entry.Media.Title != "" {
			return entry.Media.Artist + " - " + entry.Media.Title
		}
		if entry.Media.Title != "" {
			return entry.Media.Title
		}
		return entry.Media.Ref.ID
	}

	return ""
}
