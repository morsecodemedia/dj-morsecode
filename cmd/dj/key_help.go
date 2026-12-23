package main

import "github.com/morsecodemedia/dj-morsecode/internal/ui"

func (m model) keyHelpRows() []string {
	switch {
	case m.StationHealthOpen && m.DuplicateReview.Open:
		return []string{"[ or ]   Change duplicate group", "↑/↓   Select station", "h   Review hiding", "r   Check redirects", "Esc   Station Health"}
	case m.StationHealthOpen:
		return []string{"/   Search by name, ID, genre, or tag", "Tab   Warnings, all, or unobserved", "d   Review duplicates", "e   Compare endpoints", "Enter   Tune", "r   Repair primary", "p   Promote backup", "Esc   Back"}
	case m.Discovery.SourcesOpen:
		return []string{"↑/↓   Select source", "Enter   Retry failed source", "Esc   Results"}
	case m.Discovery.Open && !m.Discovery.Recap:
		return []string{"/   Search again", "Tab   Change scope while editing", "r   Source status and retry", "Enter   Play or open", "Esc   Back"}
	case m.LibraryPicker.Open && m.LibraryPicker.Matches:
		return []string{"↑/↓ or j/k   Move", "Enter   Play copy", "a   Queue copy", "s   Attach copy", "Esc   Back"}
	case m.LibraryPicker.Open && m.LibraryPicker.Remote != "":
		return []string{"↑/↓ or j/k   Move", "/   Search " + m.LibraryPicker.remoteLabel(), "Enter   Open artist/album or play track", "a   Queue track or album", "Esc   Back"}
	case m.LibraryPicker.Open:
		return []string{"↑/↓ or j/k   Move", "/   Search music", "Enter   Play track", "a   Queue track",
			"A   Queue album", "F   Queue folder", "r   Rescan", "Esc   Back"}
	case m.MediaQueueOpen && m.SkippedQueueOpen:
		return []string{"↑/↓ or j/k   Move", "r   Return item to queue", "d   Remove item", "Tab   Upcoming queue", "Esc   Back"}
	case m.MediaQueueOpen:
		return []string{"↑/↓ or j/k   Move", "Enter   Start queue", "[ or ]   Reorder", "d   Remove", "s   Save named queue", "b   Browse named queues", "Tab   Skipped items", "Esc   Back"}
	case m.SavedMoments.Open:
		return []string{"/   Search moments, episodes, books, and shows", "↑/↓   Select", "Enter   Jump to saved timestamp", "Esc   Back"}
	case m.SavedTracksOpen:
		return []string{"↑/↓ or j/k   Move", "Enter   Play saved source", "a   Queue saved source",
			"l   Related tracks", "f   Find playable copies", "w   Browser music search", "d   Remove", "Esc   Back"}
	case m.HistoryDetail != nil:
		return []string{"r   Replay or retune", "a   Queue media", "f   Save track", "l   Related tracks", "w   Browser music search", "Esc   Back"}
	case m.ListeningHistoryOpen:
		return []string{"↑/↓ or j/k   Move", "/   Search history", "Tab   Filter entry type", "Enter   Entry details", "x   Export filtered history", "Esc   Back"}
	case m.StationPickerOpen:
		rows := []string{"↑/↓ or j/k   Move", "/   Search stations", "Enter   Tune"}
		if m.HiddenStationsOnly {
			return append(rows, "d   Restore station", "Esc   Back")
		}
		return append(rows, "f   Toggle favorite", "d   Hide station", "Esc   Back")
	default:
		return []string{"↑/↓ or j/k   Move", "Enter   Select", "Ctrl+K   Command palette", "Ctrl+T   Sleep timer", "t   Tune menu", "c   Playback menu", "e   Explore menu", "i   Info menu", "Esc   Back"}
	}
}

func (m model) renderKeyHelp() string {
	rows := m.keyHelpRows()
	start := min(m.HelpOffset, max(0, len(rows)-m.infoListRows()))
	return ui.RenderInfoList("KEYBOARD HELP", rows[start:min(len(rows), start+m.infoListRows())], m.Width, "↑/↓ scroll • esc back")
}
