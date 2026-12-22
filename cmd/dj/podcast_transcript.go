package main

import (
	"context"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type transcriptView struct {
	Open    bool
	Follow  bool
	Offset  int
	Request uint64
	RootID  int64
	Cancel  context.CancelFunc
	Data    podcast.Transcript
	Status  string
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

func (m model) transcriptRows() ([]string, int) {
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
	for i, cue := range view.Data.Cues {
		label := ui.PlainLine(cue.Text)
		if view.Data.Timed {
			label = cue.Start.Truncate(time.Second).String() + "  " + label
		}
		if i == active {
			activeRow = len(rows)
			label = "▶ " + label
		}
		rows = append(rows, strings.Split(ansi.Hardwrap(label, max(1, width), false), "\n")...)
	}
	return rows, activeRow
}

func (m model) updateTranscriptKey(key string) model {
	view := &m.Transcript
	switch key {
	case "esc", "p":
		if view.Cancel != nil {
			view.Cancel()
			view.Cancel = nil
		}
		view.Open = false
	case "f":
		view.Follow = view.Data.Timed
	case "up", "k", "down", "j":
		rows, active := m.transcriptRows()
		if view.Follow {
			view.Offset = active
			view.Follow = false
		}
		delta := 1
		if key == "up" || key == "k" {
			delta = -1
		}
		view.Offset = max(0, min(view.Offset+delta, max(0, len(rows)-m.infoListRows())))
	}
	return m
}

func (m model) renderTranscript() string {
	rows, active := m.transcriptRows()
	offset := m.Transcript.Offset
	if m.Transcript.Follow {
		offset = active
	}
	start := min(offset, max(0, len(rows)-m.infoListRows()))
	rows = rows[start:min(len(rows), start+m.infoListRows())]
	if m.Transcript.Status != "" {
		rows = append(rows, m.Transcript.Status)
	}
	footer := "↑/↓ scroll • esc back"
	if m.Transcript.Data.Timed {
		footer = "↑/↓ scroll • f follow playback • esc back"
	}
	return ui.RenderInfoList("PUBLISHER TRANSCRIPT", rows, m.Width, footer)
}
