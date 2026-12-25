package main

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type audiobookShelf struct {
	Open    bool
	Request uint64
	Index   int
	Books   []audiobookParts
	Status  string
}
type audiobookShelfResult struct {
	Request uint64
	Books   []audiobookParts
	Err     error
}

func (m model) openAudiobookShelf() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	request := m.AudiobookShelf.Request + 1
	m.AudiobookShelf = audiobookShelf{Open: true, Request: request, Status: "Scanning for local audiobooks…"}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items, err := m.discoverLocalItems(ctx)
		cached := loadLocalIndex(localIndexPath())
		var audio []source.MediaItem
		for _, item := range items {
			if item.Kind != source.MediaAudiobook {
				continue
			}
			if entry, ok := cached[item.Ref.URI]; ok {
				item = entry.Item
			}
			audio = append(audio, item)
		}
		var books []audiobookParts
		seen := make(map[string]bool)
		for _, item := range audio {
			book := localBookGroup(audio, item)
			if seen[book.Key] {
				continue
			}
			seen[book.Key] = true
			books = append(books, book)
		}
		slices.SortStableFunc(books, func(a, b audiobookParts) int { return cmp.Compare(a.Title, b.Title) })
		return audiobookShelfResult{request, books, err}
	}
}

func (m model) receiveAudiobookShelf(msg audiobookShelfResult) model {
	v := &m.AudiobookShelf
	if !v.Open || msg.Request != v.Request {
		return m
	}
	v.Books, v.Status = msg.Books, ""
	if msg.Err != nil {
		v.Status = safeDiagnostic(msg.Err.Error())
	}
	if path, err := bookProgressPath(); err == nil {
		markers, _ := readOptionalJSON[map[string]string](path)
		for i := range v.Books {
			book := &v.Books[i]
			book.Checkpoint = markers[book.Key]
			book.Index = max(0, slices.IndexFunc(book.Items, func(item source.MediaItem) bool { return item.Ref.ID == book.Checkpoint }))
		}
	}
	return m
}

func (m model) updateAudiobookShelf(key string) (tea.Model, tea.Cmd) {
	v := &m.AudiobookShelf
	switch key {
	case "esc":
		v.Open = false
	case "r":
		return m.openAudiobookShelf()
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Books)-1))
	case "enter":
		if len(v.Books) > 0 {
			next, started := m.loadBookPart(v.Books[v.Index], true)
			if started {
				next.AudiobookShelf.Open = false
				return next, nil
			}
			v.Status = next.PlaybackStatus
		}
	}
	return m, nil
}

func (m model) renderAudiobookShelf() string {
	v := m.AudiobookShelf
	const footer = "↑↓ choose • ↵ resume • r refresh • esc"
	var rows []string
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	if len(v.Books) == 0 {
		rows = append(rows, "No local audiobooks found.")
	}
	count := m.visibleListRows(footer, len(rows))
	start := min(max(0, v.Index-count/2), max(0, len(v.Books)-count))
	for i, book := range v.Books[start:min(start+count, len(v.Books))] {
		line := fmt.Sprintf("%s · part %d/%d", book.Title, book.Index+1, len(book.Items))
		var remaining time.Duration
		for _, item := range book.Items[book.Index:] {
			remaining += item.Duration
		}
		if book.Checkpoint == completedBookCheckpoint {
			line = book.Title + " · finished"
		} else if remaining > 0 {
			line += " · " + max(0, remaining-m.mediaPosition(book.Items[book.Index])).Round(time.Minute).String() + " remaining"
		}
		if start+i == v.Index {
			line = "▶ " + line
		}
		rows = append(rows, line)
	}
	return ui.RenderWrappedControls("AUDIOBOOK SHELF", rows, m.Width, footer)
}
