package main

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type transcriptSearchHit struct {
	Episode source.MediaItem
	Text    string
	At      time.Duration
	Timed   bool
}

type transcriptLibrary struct {
	Open, Editing bool
	Request       uint64
	Query, Status string
	Hits          []transcriptSearchHit
	Index         int
}

type transcriptLibraryResult struct {
	Request uint64
	Hits    []transcriptSearchHit
	Err     error
}

func (m model) updateTranscriptLibrary(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.TranscriptLibrary
	if v.Editing {
		switch key.String() {
		case "esc":
			v.Editing = false
		case "enter":
			query := strings.TrimSpace(v.Query)
			if query == "" {
				return m, nil
			}
			v.Editing = false
			v.Status = "Searching downloaded transcripts…"
			v.Request++
			request := v.Request
			return m, func() tea.Msg {
				items, err := downloadedEpisodes()
				result := transcriptLibraryResult{Request: request, Err: err}
				for _, item := range items {
					transcript := readOfflineEpisodeMetadata(item).Transcript
					for _, cue := range transcript.Cues {
						if matchesDiscovery(query, cue.Text) {
							result.Hits = append(result.Hits, transcriptSearchHit{item, cue.Text, cue.Start, transcript.Timed})
							if len(result.Hits) == 200 {
								return result
							}
						}
					}
				}
				return result
			}
		default:
			v.Query = editLine(v.Query, key)
		}
		return m, nil
	}
	switch key.String() {
	case "esc":
		v.Open = false
	case "/":
		v.Editing = true
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(max(0, len(v.Hits)-1), v.Index+1)
	case "enter":
		if len(v.Hits) > 0 {
			hit := v.Hits[v.Index]
			start := time.Duration(0)
			if hit.Timed {
				start = hit.At
			}
			m = m.playMediaBookmark(hit.Episode, start)
			m.TranscriptLibrary.Open = false
		}
	}
	return m, nil
}

func (m model) receiveTranscriptLibrary(result transcriptLibraryResult) model {
	v := &m.TranscriptLibrary
	if v.Open && v.Request == result.Request {
		v.Hits, v.Index, v.Status = result.Hits, 0, ""
		if result.Err != nil {
			v.Status = result.Err.Error()
		}
	}
	return m
}

func (m model) renderTranscriptLibrary() string {
	v := m.TranscriptLibrary
	footer := "/ search • ↑↓ result • ↵ play • esc"
	rows := []string{"Search  " + v.Query}
	if v.Editing {
		return ui.RenderWrappedControls("OFFLINE TRANSCRIPT SEARCH", rows, m.Width, "↵ search • esc cancel")
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	} else if len(v.Hits) == 0 {
		rows = append(rows, "No transcript matches.")
	}
	count := m.visibleListRows(footer, len(rows))
	start := min(max(0, v.Index-count/2), max(0, len(v.Hits)-count))
	for i, item := range v.Hits[start:min(start+count, len(v.Hits))] {
		row := item.Episode.Title + " · " + ui.PlainLine(item.Text)
		if item.Timed {
			row = item.At.Round(time.Second).String() + " · " + row
		}
		if i+start == v.Index {
			row = "▶ " + row
		}
		rows = append(rows, row)
	}
	return ui.RenderWrappedControls("OFFLINE TRANSCRIPT SEARCH", rows, m.Width, footer)
}
