package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type historySearch struct {
	Query string
	Words []string
	From  time.Time
	Until time.Time
}

func parseHistorySearch(query string) (historySearch, error) {
	search := historySearch{Query: strings.TrimSpace(query)}
	for _, word := range strings.Fields(strings.ToLower(query)) {
		key, value, found := strings.Cut(word, ":")
		if !found || (key != "from" && key != "to") {
			search.Words = append(search.Words, word)
			continue
		}
		date, err := time.ParseInLocation(time.DateOnly, value, time.Local)
		if err != nil {
			return historySearch{}, fmt.Errorf("use %s:YYYY-MM-DD", key)
		}
		if key == "from" {
			search.From = date
		} else {
			search.Until = date.AddDate(0, 0, 1)
		}
	}
	if !search.From.IsZero() && !search.Until.IsZero() && !search.From.Before(search.Until) {
		return historySearch{}, fmt.Errorf("from date must be on or before the to date")
	}
	return search, nil
}

func (s historySearch) matches(entry history.Entry) bool {
	if (!s.From.IsZero() && entry.PlayedAt.Before(s.From)) ||
		(!s.Until.IsZero() && !entry.PlayedAt.Before(s.Until)) {
		return false
	}
	if len(s.Words) == 0 {
		return true
	}
	text := strings.ToLower(strings.Join([]string{ui.ListeningEntryLabel(entry), entry.StationID, entry.Media.Artist, entry.Media.Title}, " "))
	for _, word := range s.Words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func (m model) updateHistorySearch(msg tea.KeyMsg) model {
	switch msg.String() {
	case "esc":
		m.HistorySearchOpen = false
	case "enter":
		search, err := parseHistorySearch(m.HistorySearchDraft)
		if err != nil {
			m.HistorySearchError = err.Error()
			return m
		}
		m.HistorySearch = search
		m.HistorySearchOpen = false
		m.ListeningHistoryOffset = 0
	default:
		m.HistorySearchDraft = editLine(m.HistorySearchDraft, msg)
		m.HistorySearchError = ""
	}
	return m
}
