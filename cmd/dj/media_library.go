package main

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type libraryPicker struct {
	Open       bool
	Index      int
	Items      []source.MediaItem
	Query      string
	Searching  bool
	Status     string
	CancelScan context.CancelFunc
	Request    uint64
}

type libraryItemsMsg struct {
	Request uint64
	Items   []source.MediaItem
	Err     error
}

func (m model) openLocalLibrary() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	ctx, cancel := context.WithCancel(context.Background())
	request := m.LibraryPicker.Request + 1
	m.LibraryPicker = libraryPicker{Open: true, CancelScan: cancel, Request: request, Status: "Scanning music folder…"}
	catalog := library.MediaCatalog{Directory: m.MusicDirectory}
	return m, func() tea.Msg {
		items, err := catalog.Items(ctx)
		return libraryItemsMsg{Request: request, Items: items, Err: err}
	}
}

func (m model) updateLibraryItems(msg libraryItemsMsg) model {
	picker := &m.LibraryPicker
	if !picker.Open || picker.Request != msg.Request {
		return m
	}
	picker.CancelScan()
	picker.CancelScan = nil
	picker.Items = msg.Items
	picker.Status = ""
	if msg.Err != nil {
		picker.Status = msg.Err.Error()
	} else if len(msg.Items) == 0 {
		picker.Status = "No supported audio files found."
	}
	return m
}

func (p libraryPicker) matches() []source.MediaItem {
	words := strings.Fields(strings.ToLower(p.Query))
	if len(words) == 0 {
		return p.Items
	}
	var result []source.MediaItem
	for _, item := range p.Items {
		candidate := strings.ToLower(item.Ref.Name)
		matched := true
		for _, word := range words {
			if !strings.Contains(candidate, word) {
				matched = false
				break
			}
		}
		if matched {
			result = append(result, item)
		}
	}
	return result
}

func (m model) updateLocalLibrary(msg tea.KeyMsg) model {
	p := &m.LibraryPicker
	if p.Searching {
		switch msg.String() {
		case "enter", "esc":
			p.Searching = false
		default:
			p.Query = editLine(p.Query, msg)
			p.Index = 0
		}
		return m
	}

	items := p.matches()
	switch msg.String() {
	case "esc":
		if p.CancelScan != nil {
			p.CancelScan()
		}
		p.Open = false
	case "/":
		p.Searching = true
	case "up", "k":
		p.Index = max(0, p.Index-1)
	case "down", "j":
		p.Index = min(p.Index+1, max(0, len(items)-1))
	case "a", "enter":
		if p.Index >= len(items) {
			return m
		}
		item := items[p.Index]
		if msg.String() == "a" {
			m = m.enqueueMedia(item)
			m.LibraryPicker.Status = m.PlaybackStatus
		} else if next, started := m.loadSourceMedia(item); started {
			next.LibraryPicker.Open = false
			return next
		} else {
			p.Status = next.PlaybackStatus
		}
	}
	return m
}

func (m model) renderLocalLibrary() string {
	p := m.LibraryPicker
	items := p.matches()
	rows := mediaRows(items, p.Index, max(1, m.infoListRows()-2), false)
	if p.Status != "" {
		rows = append(rows, p.Status)
	} else if p.Query != "" && len(items) == 0 {
		rows = append(rows, "No tracks match the search.")
	}
	if p.Searching || p.Query != "" {
		rows = append([]string{"Search  " + p.Query}, rows...)
	}
	footer := "/ search • enter play • a add to queue • esc back"
	if p.Searching {
		footer = "enter done • ctrl+u clear • esc back to list"
	}
	return ui.RenderInfoList("LOCAL MUSIC", rows, m.Width, footer)
}
