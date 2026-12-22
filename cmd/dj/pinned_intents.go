package main

import (
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func pinID(intent radio.Intent) string {
	return string(intent.Type) + "-" + intent.ID
}

func (m model) togglePinnedIntent(intent radio.Intent) model {
	if m.PinnedIntents == nil {
		m.PlaybackStatus = "Favorite vibes and moods are unavailable."
	} else if err := m.PinnedIntents.Toggle(pinID(intent)); err != nil {
		m.PlaybackStatus = err.Error()
	} else if m.PinnedIntents.Contains(pinID(intent)) {
		m.PlaybackStatus = "Pinned " + intent.Name + "."
	} else {
		m.PlaybackStatus = "Unpinned " + intent.Name + "."
	}
	return m
}

func (m model) withPinStatus(intent radio.Intent, view string) string {
	hint := "f pin " + intent.Name
	if m.PinnedIntents.Contains(pinID(intent)) {
		hint = "f unpin " + intent.Name
	}
	return ui.AppendStatus(view, appendPlaybackStatus(hint, m.PlaybackStatus), m.Width)
}

func (m model) updatePinnedPicker(key string) model {
	intents := m.pinnedIntents()
	switch key {
	case "esc":
		m.PinnedPickerOpen = false
	case "up", "k":
		m.PinnedIndex = max(0, m.PinnedIndex-1)
	case "down", "j":
		m.PinnedIndex = min(m.PinnedIndex+1, max(0, len(intents)-1))
	case "enter", "f":
		if len(intents) == 0 {
			return m
		}
		intent := intents[min(m.PinnedIndex, len(intents)-1)]
		if key == "enter" {
			return m.startExplicitIntent(intent)
		}
		m = m.togglePinnedIntent(intent)
		m.PinnedIndex = min(m.PinnedIndex, max(0, len(m.pinnedIntents())-1))
	}
	return m
}

func (m model) renderPinnedPicker() string {
	intents := m.pinnedIntents()
	index := min(m.PinnedIndex, max(0, len(intents)-1))
	count := max(1, m.infoListRows()-1)
	start := max(0, index-count+1)
	var rows []string
	for i, intent := range intents[start:min(len(intents), start+count)] {
		label := intent.Name + " • " + string(intent.Type)
		if start+i == index {
			label = "› " + label
		}
		rows = append(rows, label)
	}
	if len(rows) == 0 {
		rows = append(rows, "Pin a vibe or mood from its picker.")
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderInfoList("FAVORITE VIBES AND MOODS", rows, m.Width, "↑/↓ move • enter start • f unpin • esc back")
}
