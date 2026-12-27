package main

import (
	"fmt"
	"strconv"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func (m model) updateContext(
	msg contextMsg,
) (tea.Model, tea.Cmd) {
	if msg.TrackID != m.LastTrack {
		return m, nil
	}

	if msg.Err != nil {
		return m, nil
	}

	if !msg.OK {
		return m, nil
	}

	m.TrackContext =
		metadata.MergeTrackContext(
			m.TrackContext,
			msg.Context,
		)

	for _, note := range msg.Context.Notes {
		m.addTrackPopup(note)
	}
	release := msg.Context.Release
	if len(msg.Context.Notes) == 0 && release.Title != "" && len(release.Date) >= 4 && release.Provider != "" {
		if year, err := strconv.Atoi(release.Date[:4]); err == nil && year > 0 && year <= time.Now().Year() {
			m.addTrackPopup(metadata.TrackNote{Text: fmt.Sprintf("Released on %s in %d.", release.Title, year), Source: release.Provider})
		}
	}
	return m, nil
}
