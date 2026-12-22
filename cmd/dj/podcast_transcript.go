package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type transcriptView struct {
	Open         bool
	Follow       bool
	Offset       int
	Request      uint64
	RootID       int64
	Cancel       context.CancelFunc
	Data         podcast.Transcript
	Status       string
	Searching    bool
	Draft, Query string
	Match        int
}

type transcriptMsg struct {
	Request uint64
	RootID  int64
	Data    podcast.Transcript
	Err     error
}

func (m model) openTranscript() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	if m.Transcript.Cancel != nil {
		m.Transcript.Cancel()
	}
	request, root := m.Transcript.Request+1, m.PlayingEntryID
	m.Transcript = transcriptView{Open: true, Follow: true, Request: request, RootID: root}
	item := m.SourceMedia
	if item.TranscriptURL == "" {
		m.Transcript.Status = "No publisher transcript is available for this episode."
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	m.Transcript.Cancel = cancel
	m.Transcript.Status = "Loading publisher transcript…"
	return m, func() tea.Msg {
		data, err := podcast.ReadTranscript(ctx, item)
		return transcriptMsg{Request: request, RootID: root, Data: data, Err: err}
	}
}

func (m model) updateTranscript(msg transcriptMsg) model {
	view := &m.Transcript
	if !view.Open || view.Request != msg.Request || view.RootID != msg.RootID || m.PlayingEntryID != msg.RootID {
		return m
	}
	if view.Cancel != nil {
		view.Cancel()
		view.Cancel = nil
	}
	view.Data, view.Status = msg.Data, ""
	if msg.Err != nil {
		view.Status = msg.Err.Error()
	}
	return m
}

func (m model) transcriptRows() ([]string, int, []int, []int) {
	view := m.Transcript
	active := -1
	if view.Data.Timed {
		active = sort.Search(len(view.Data.Cues), func(i int) bool { return view.Data.Cues[i].Start > m.LastPlayback.Position }) - 1
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	var rows []string
	activeRow := 0
	var matchRows, matchCues []int
	for i, cue := range view.Data.Cues {
		label := ui.PlainLine(cue.Text)
		if view.Query != "" && strings.Contains(strings.ToLower(label), strings.ToLower(view.Query)) {
			if view.Match == len(matchRows) {
				label = "◆ " + label
			}
			matchRows = append(matchRows, len(rows))
			matchCues = append(matchCues, i)
		}
		if view.Data.Timed {
			label = cue.Start.Truncate(time.Second).String() + "  " + label
		}
		if i == active {
			activeRow = len(rows)
			label = "▶ " + label
		}
		rows = append(rows, strings.Split(ansi.Hardwrap(label, max(1, width), false), "\n")...)
	}
	return rows, activeRow, matchRows, matchCues
}

func (m model) updateTranscriptKey(msg tea.KeyMsg) model {
	view := &m.Transcript
	key := msg.String()
	if view.Searching {
		switch key {
		case "esc":
			view.Searching = false
		case "enter":
			view.Query = strings.TrimSpace(view.Draft)
			view.Searching, view.Follow, view.Match = false, false, 0
			_, _, matches, _ := m.transcriptRows()
			if len(matches) > 0 {
				view.Offset = matches[0]
			}
		default:
			view.Draft = editLine(view.Draft, msg)
		}
		return m
	}
	switch key {
	case "/":
		view.Searching = true
		view.Draft = view.Query
	case "n", "N", "enter":
		_, _, rows, cues := m.transcriptRows()
		if len(rows) == 0 {
			return m
		}
		if key == "enter" {
			if view.Data.Timed {
				if err := m.seekToMediaPosition(view.Data.Cues[cues[view.Match]].Start); err != nil {
					view.Status = err.Error()
				} else {
					view.Status = ""
					view.Follow = true
				}
			}
		} else {
			step := 1
			if key == "N" {
				step = -1
			}
			view.Match = (view.Match + len(rows) + step) % len(rows)
			view.Offset = rows[view.Match]
			view.Follow = false
		}
	case "esc", "p":
		if view.Cancel != nil {
			view.Cancel()
			view.Cancel = nil
		}
		view.Open = false
	case "f":
		view.Follow = view.Data.Timed
	case "up", "k", "down", "j":
		rows, active, _, _ := m.transcriptRows()
		if view.Follow {
			view.Offset = active
			view.Follow = false
		}
		delta := 1
		if key == "up" || key == "k" {
			delta = -1
		}
		view.Offset = max(0, min(view.Offset+delta, max(0, len(rows)-m.transcriptVisibleRows())))
	}
	return m
}

func (m model) renderTranscript() string {
	rows, active, matches, _ := m.transcriptRows()
	offset := m.Transcript.Offset
	if m.Transcript.Follow {
		offset = active
	}
	count := m.transcriptVisibleRows()
	start := min(offset, max(0, len(rows)-count))
	rows = rows[start:min(len(rows), start+count)]
	if m.Transcript.Status != "" {
		rows = append(rows, m.Transcript.Status)
	}
	if m.Transcript.Searching {
		rows = append([]string{"Search  " + m.Transcript.Draft + "▏"}, rows...)
	} else if m.Transcript.Query != "" {
		rows = append([]string{fmt.Sprintf("%d matches for %q", len(matches), m.Transcript.Query)}, rows...)
	}
	return ui.RenderWrappedControls("PUBLISHER TRANSCRIPT", rows, m.Width, m.transcriptControls())
}

func (m model) transcriptControls() string {
	if m.Transcript.Searching {
		return "enter find • esc cancel"
	}
	if m.Transcript.Query != "" {
		if m.Transcript.Data.Timed {
			return "n next • N previous • enter seek • / search • esc back"
		}
		return "n next • N previous • / search • esc back"
	}
	if m.Transcript.Data.Timed {
		return "/ search • f follow • ↑/↓ scroll • esc back"
	}
	return "/ search • ↑/↓ scroll • esc back"
}

func (m model) transcriptVisibleRows() int {
	reserved := 0
	if m.Transcript.Searching || m.Transcript.Query != "" {
		reserved++
	}
	if m.Transcript.Status != "" {
		reserved++
	}
	return m.visibleListRows(m.transcriptControls(), reserved)
}
