package main

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type transcriptView struct {
	Open         bool
	Item         source.MediaItem
	Follow       bool
	Offset       int
	Request      uint64
	RootID       int64
	Cancel       context.CancelFunc
	Data         podcast.Transcript
	Local        podcast.Transcript
	Status       string
	Searching    bool
	Draft, Query string
	Match        int
	Version      int
	Versions     int
	Speaker      string
}

type transcriptMsg struct {
	Request uint64
	RootID  int64
	Data    podcast.Transcript
	Version int
	Err     error
}

func (m model) openTranscript() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	if m.Transcript.Cancel != nil {
		m.Transcript.Cancel()
	}
	request, root := m.Transcript.Request+1, m.PlayingEntryID
	m.Transcript = transcriptView{Open: true, Follow: true, Request: request, RootID: root}
	m.Transcript.Item = m.SourceMedia
	for _, cached := range m.EpisodeCache[m.SourceMedia.Ref.Source.URI].Episodes {
		if cached.Ref.ID == m.SourceMedia.Ref.ID && len(podcast.TranscriptVersions(cached)) > len(podcast.TranscriptVersions(m.Transcript.Item)) {
			m.Transcript.Item = cached
			break
		}
	}
	m.Transcript.Versions = len(podcast.TranscriptVersions(m.Transcript.Item))
	m.Transcript.Local = readLocalTranscript(m.Transcript.Item)
	if len(m.Transcript.Local.Cues) > 0 {
		m.Transcript.Versions++
		return m.loadTranscriptVersion(m.Transcript.Versions - 1)
	}

	if data, version, status := availablePublisherTranscript(m.Transcript.Item); len(data.Cues) > 0 {
		m.Transcript.Data, m.Transcript.Version, m.Transcript.Follow = data, version, data.Timed
		m.Transcript.Status = status
		return m, nil
	}
	if m.Transcript.Versions == 0 {
		m.Transcript.Status = "No publisher transcript is available for this episode."
		return m, nil
	}
	return m.loadTranscriptVersion(0)
}

func (m model) loadTranscriptVersion(start int) (tea.Model, tea.Cmd) {
	view := &m.Transcript
	if view.Cancel != nil {
		view.Cancel()
	}
	if len(view.Local.Cues) > 0 && start == view.Versions-1 {
		view.Request++
		view.Cancel = nil
		view.Data, view.Version, view.Status, view.Speaker = view.Local, start, "Local transcript edition.", ""
		view.Offset, view.Match, view.Follow = 0, 0, view.Local.Timed
		return m, nil
	}
	if data, version, status := availablePublisherTranscript(view.Item); len(data.Cues) > 0 && version == start {
		view.Request++
		view.Cancel = nil
		view.Data, view.Version, view.Status, view.Speaker = data, start, status, ""
		view.Offset, view.Match, view.Follow = 0, 0, data.Timed
		return m, nil
	}

	view.Request++
	request, root, item := view.Request, view.RootID, view.Item
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Second)
	view.Cancel = cancel
	view.Status = "Loading publisher transcript…"
	return m, func() tea.Msg {
		data, version, err := podcast.ReadTranscriptVersion(ctx, item, start)
		return transcriptMsg{Request: request, RootID: root, Data: data, Version: version, Err: err}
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
	if msg.Err != nil {
		view.Status = msg.Err.Error()
		return m
	}
	if len(view.Data.Cues) > 0 && view.Version == msg.Version {
		view.Status = "Other transcript versions are unavailable."
		return m
	}
	data, warning := reviewedTranscript(view.Item, msg.Data, [32]byte{})
	view.Data, view.Version, view.Status, view.Speaker = data, msg.Version, warning, ""
	view.Offset, view.Match, view.Follow = 0, 0, data.Timed
	return m
}

func (m model) transcriptRows() ([]string, int, []int, []int) {
	rows, active, matches, matchCues, _ := m.transcriptLayout()
	return rows, active, matches, matchCues
}

func (v transcriptView) speakers() []string {
	var speakers []string
	for _, cue := range v.Data.Cues {
		if cue.Speaker != "" && !slices.Contains(speakers, cue.Speaker) {
			speakers = append(speakers, cue.Speaker)
		}
	}
	return speakers
}

func (v transcriptView) cues() []podcast.Cue {
	if v.Speaker == "" {
		return v.Data.Cues
	}
	var cues []podcast.Cue
	for _, cue := range v.Data.Cues {
		if cue.Speaker == v.Speaker {
			cues = append(cues, cue)
		}
	}
	return cues
}

func (m model) transcriptLayout() ([]string, int, []int, []int, []int) {
	view := m.Transcript
	active := -1
	cues := view.cues()
	if view.Data.Timed {
		for i, cue := range cues {
			if !cue.Untimed && cue.Start <= m.LastPlayback.Position && (active < 0 || cue.Start >= cues[active].Start) {
				active = i
			}
		}
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	var rows []string
	activeRow := 0
	var matchRows, matchCues, cueRows []int
	for i, cue := range cues {
		cueRows = append(cueRows, len(rows))
		label := ui.PlainLine(cue.Text)
		if cue.Speaker != "" && !strings.HasPrefix(cue.Text, cue.Speaker+": ") {
			label = ui.PlainLine(cue.Speaker) + " · " + label
		}
		if view.Query != "" && strings.Contains(strings.ToLower(label), strings.ToLower(view.Query)) {
			if view.Match == len(matchRows) {
				label = "◆ " + label
			}
			matchRows = append(matchRows, len(rows))
			matchCues = append(matchCues, i)
		}
		if view.Data.Timed && !cue.Untimed {
			label = cue.Start.Truncate(time.Second).String() + "  " + label
		}
		if i == active {
			activeRow = len(rows)
			label = "▶ " + label
		}
		rows = append(rows, strings.Split(ansi.Hardwrap(label, max(1, width), false), "\n")...)
	}
	return rows, activeRow, matchRows, matchCues, cueRows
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
	case "tab":
		speakers := view.speakers()
		if len(speakers) > 0 {
			i := slices.Index(speakers, view.Speaker) + 1
			view.Speaker = append([]string{""}, speakers...)[(i+1)%(len(speakers)+1)]
			view.Offset, view.Match = 0, 0
			_, _, matches, _ := m.transcriptRows()
			if len(matches) > 0 && !view.Follow {
				view.Offset = matches[0]
			}
		}
	case "/":
		view.Searching = true
		view.Draft = view.Query
	case "b":
		return m.bookmarkTranscriptCue()
	case "n", "N", "enter":
		_, _, rows, cues := m.transcriptRows()
		if len(rows) == 0 {
			return m
		}
		if key == "enter" {
			selected := view.cues()[cues[view.Match]]
			if view.Data.Timed && !selected.Untimed {
				if err := m.seekToMediaPosition(selected.Start); err != nil {
					view.Status = err.Error()
				} else {
					view.Status = ""
					view.Follow = true
				}
			} else {
				view.Status = "This paragraph has no playback timestamp."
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
	title := "PUBLISHER TRANSCRIPT"
	if m.Transcript.Speaker != "" {
		title += " · " + ui.PlainLine(m.Transcript.Speaker)
	}
	if m.Transcript.Versions > 1 {
		title += fmt.Sprintf(" · %d/%d", m.Transcript.Version+1, m.Transcript.Versions)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, m.transcriptControls())
}

func (m model) transcriptControls() string {
	if m.Transcript.Searching {
		return "enter find • esc cancel"
	}
	versions := ""
	if m.Transcript.Versions > 1 {
		versions = " • v next version"
	}
	if len(m.Transcript.speakers()) > 0 {
		versions += " • tab speaker"
	}
	if m.Transcript.Query != "" {
		if m.Transcript.Data.Timed {
			return "n next • N previous • enter seek • b save moment • / search" + versions + " • esc back"
		}
		return "n next • N previous • / search" + versions + " • esc back"
	}
	if m.Transcript.Data.Timed {
		return "/ search • f follow • b save moment • ↑/↓ scroll" + versions + " • esc back"
	}
	return "/ search • ↑/↓ scroll" + versions + " • esc back"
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

func (m model) bookmarkTranscriptCue() model {
	view := m.Transcript
	cues := view.cues()
	if !view.Data.Timed || len(cues) == 0 || view.RootID != m.PlayingEntryID ||
		m.PlayingEntryID == 0 || !m.SourceMedia.Valid() || !isSpokenWord(m.SourceMedia) {
		return m
	}
	_, active, _, matches, rows := m.transcriptLayout()
	var index int
	switch {
	case view.Query != "" && view.Match < len(matches):
		index = matches[view.Match]
	case view.Follow:
		index = max(0, sort.Search(len(rows), func(i int) bool { return rows[i] > active })-1)
	default:
		index = max(0, sort.Search(len(rows), func(i int) bool { return rows[i] > view.Offset })-1)
	}
	cue := cues[index]
	if cue.Untimed {
		m.Transcript.Status = "This paragraph has no playback timestamp."
		return m
	}
	m = m.openMediaBookmarks(m.SourceMedia)
	if m.MediaBookmarks.Dir != "" {
		label := []rune(cleanStationName(cue.Text))
		m.MediaBookmarks.Naming = true
		m.MediaBookmarks.Position = cue.Start
		m.MediaBookmarks.Name = string(label[:min(len(label), 100)])
	}
	return m
}

func availablePublisherTranscript(item source.MediaItem) (podcast.Transcript, int, string) {
	meta := readOfflineEpisodeMetadata(item)
	if len(meta.Transcript.Cues) > 0 {
		data, status := reviewedTranscript(item, meta.Transcript, meta.TranscriptEnclosure)
		return data, meta.TranscriptVersion, appendPlaybackStatus("Downloaded publisher transcript.", status)
	}
	cached := cachedTranscript(item)
	if len(cached.Data.Cues) > 0 {
		data, status := reviewedTranscript(item, cached.Data, cached.Enclosure)
		return data, cached.Version, appendPlaybackStatus("Cached publisher transcript.", status)
	}
	return podcast.Transcript{}, 0, ""
}
