package main

import "github.com/morsecodemedia/dj-morsecode/internal/ui"

func (m model) keyHelpRows() []string {
	switch {
	case m.LibraryPicker.Open && m.LibraryPicker.Remote:
		return []string{"↑/↓ or j/k   Move", "/   Search Navidrome", "Enter   Search or play", "a   Queue track", "Esc   Back"}
	case m.LibraryPicker.Open:
		return []string{"↑/↓ or j/k   Move", "/   Search music", "Enter   Play track", "a   Queue track",
			"A   Queue album", "F   Queue folder", "r   Rescan", "Esc   Back"}
	case m.MediaQueueOpen:
		return []string{"↑/↓ or j/k   Move", "Enter   Start queue", "[ or ]   Reorder", "d   Remove", "Esc   Back"}
	case m.SavedTracksOpen:
		return []string{"↑/↓ or j/k   Move", "Enter   Play saved source", "a   Queue saved source",
			"l   Related tracks", "d   Remove", "Esc   Back"}
	case m.HistoryDetail != nil:
		return []string{"r   Replay or retune", "a   Queue media", "f   Save track", "l   Related tracks", "Esc   Back"}
	case m.ListeningHistoryOpen:
		return []string{"↑/↓ or j/k   Move", "/   Search history", "Tab   Filter entry type", "Enter   Entry details", "Esc   Back"}
	case m.StationPickerOpen:
		rows := []string{"↑/↓ or j/k   Move", "/   Search stations", "Enter   Tune"}
		if m.HiddenStationsOnly {
			return append(rows, "d   Restore station", "Esc   Back")
		}
		return append(rows, "f   Toggle favorite", "d   Hide station", "Esc   Back")
	default:
		return []string{"↑/↓ or j/k   Move", "Enter   Select", "t   Tune menu", "c   Playback menu", "e   Explore menu", "i   Info menu", "Esc   Back"}
	}
}

func (m model) renderKeyHelp() string {
	rows := m.keyHelpRows()
	start := min(m.HelpOffset, max(0, len(rows)-m.infoListRows()))
	return ui.RenderInfoList("KEYBOARD HELP", rows[start:min(len(rows), start+m.infoListRows())], m.Width, "↑/↓ scroll • esc back")
}
