package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func RenderStationPicker(
	stations []radio.Station,
	favorites *radio.Favorites,
	selected, width, height int,
	favoritesOnly, hiddenOnly, spokenOnly bool,
	status string, filtered bool,
) string {
	if width <= 0 {
		width = 72
	}
	if height <= 0 {
		height = 24
	}

	var s strings.Builder
	title := "SELECT A STATION"
	if favoritesOnly {
		title = "FAVORITE STATIONS"
	} else if hiddenOnly {
		title = "HIDDEN STATIONS"
	} else if spokenOnly {
		title = "LIVE NEWS & TALK"
	}
	s.WriteString(Center(Header.Render(ansi.Truncate(title, width, "…")), width) + "\n")
	s.WriteString(Divider(width) + "\n\n")

	if len(stations) == 0 {
		message := "No stations available."
		if hiddenOnly {
			message = "No stations hidden."
		}
		if favoritesOnly {
			message = "No favorites yet. In the station picker, press f to add one."
		}
		if filtered {
			message = "No stations match the search."
		}
		s.WriteString(Artist.Render(ansi.Truncate(message, width, "…")) + "\n")
	}

	rows := max(1, height-7)
	start := min(max(0, selected-rows/2), max(0, len(stations)-rows))
	end := min(len(stations), start+rows)
	for offset, station := range stations[start:end] {
		prefix := "  "
		style := Artist
		if start+offset == selected {
			prefix = "▶ "
			style = Title
		}
		marker := "  "
		if favorites.Contains(station.ID) {
			marker = "★ "
		}
		s.WriteString(style.Render(ansi.Truncate(prefix+marker+station.Name, width, "…")) + "\n")
	}

	if status != "" {
		s.WriteString(Footer.Render(ansi.Truncate(status, width, "…")) + "\n")
	}
	navigation := "↑/↓ or j/k to move • enter to tune"
	favoriteAction := "f favorite • d hide • esc to return"
	if favoritesOnly {
		favoriteAction = "f remove favorite • d hide • esc to return"
	}
	if hiddenOnly {
		favoriteAction = "d unhide • esc to return"
	}
	if len(stations) > 0 {
		s.WriteString(Center(Footer.Render(ansi.Truncate(navigation, width, "…")), width) + "\n")
	} else {
		favoriteAction = "esc to return"
	}
	for i, line := range ControlLines("e edit • l less like this • / search • "+favoriteAction, width) {
		if i > 0 {
			s.WriteByte('\n')
		}
		s.WriteString(Center(Footer.Render(line), width))
	}
	return s.String()
}
