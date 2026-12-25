package main

import (
	"fmt"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type queueIssue struct {
	Index   int
	Reason  string
	Choices []source.MediaItem
	Pick    int
}

type queuePreflight struct {
	Open, Review bool
	Index        int
	Original     []source.MediaItem
	Issues       []queueIssue
}

func (m model) openQueuePreflight() model {
	if !m.refreshMediaQueue() {
		return m
	}
	view := queuePreflight{Open: true, Original: slices.Clone(m.MediaQueue)}
	bookmarks := m.savedTracks()
	for i, item := range m.MediaQueue {
		if _, err := m.mediaPlaybackAddress(item); err != nil {
			issue := queueIssue{Index: i, Reason: safeDiagnostic(err.Error())}
			for _, bookmark := range bookmarks {
				copies := append([]source.MediaItem{bookmark.Media}, bookmark.Alternates...)
				if !slices.ContainsFunc(copies, func(other source.MediaItem) bool { return other.Valid() && progressKey(other) == progressKey(item) }) {
					continue
				}
				for _, other := range copies {
					if _, err := m.mediaPlaybackAddress(other); err == nil && !slices.Contains(issue.Choices, other) {
						issue.Choices = append(issue.Choices, other)
					}
				}
			}
			view.Issues = append(view.Issues, issue)
		}
	}
	m.QueuePreflight = view
	return m
}

func (m model) updateQueuePreflight(key string) model {
	v := &m.QueuePreflight
	if key == "esc" {
		if v.Review {
			v.Review = false
		} else {
			v.Open = false
		}
		return m
	}
	if len(v.Issues) == 0 {
		return m
	}
	issue := &v.Issues[v.Index]
	switch key {
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(len(v.Issues)-1, v.Index+1)
	case "a":
		if !v.Review && len(issue.Choices) > 0 {
			issue.Pick = (max(0, issue.Pick) + 1) % (len(issue.Choices) + 1)
		}
	case "d":
		if !v.Review {
			if issue.Pick == -1 {
				issue.Pick = 0
			} else {
				issue.Pick = -1
			}
		}
	case "enter":
		v.Review = true
	case "s":
		if !v.Review {
			return m
		}
		if !slices.Equal(v.Original, m.MediaQueue) {
			m.PlaybackStatus = "Queue changed. Reopen the preflight."
			v.Open = false
			return m
		}
		upcoming := make([]source.MediaItem, 0, len(v.Original))
		skipped := slices.Clone(m.SkippedMedia)
		i := 0
		for index, item := range v.Original {
			if i < len(v.Issues) && v.Issues[i].Index == index {
				change := v.Issues[i]
				i++
				if change.Pick < 0 {
					skipped = append(skipped, skippedMedia{Item: item, Reason: change.Reason})
					continue
				}
				if change.Pick > 0 {
					next := change.Choices[change.Pick-1]
					if _, err := m.mediaPlaybackAddress(next); err != nil {
						m.PlaybackStatus = "An alternate became unavailable. Reopen the preflight."
						v.Open = false
						return m
					}
					item = next
				}
			}
			upcoming = append(upcoming, item)
		}
		if m.replaceQueueState(upcoming, skipped) {
			m.QueuePreflight.Open = false
			m.PlaybackStatus = "Queue repairs saved."
		} else {
			v.Open = false
		}
	}
	return m
}

func (m model) renderQueuePreflight() string {
	v := m.QueuePreflight
	footer := "a cycle copies • d toggle skip • enter review • esc back"
	if v.Review {
		footer = "s apply reviewed repairs • esc edit"
	}
	if m.Height > 0 && m.Height <= 9 {
		footer = "a copies • d skip • ↵ review • esc"
		if v.Review {
			footer = "s apply • esc edit"
		}
	}
	rows := []string{fmt.Sprintf("%d unavailable queue items", len(v.Issues))}
	count := m.visibleListRows(footer, 1)
	start := min(max(0, v.Index-count/2), max(0, len(v.Issues)-count))
	for i, issue := range v.Issues[start:min(start+count, len(v.Issues))] {
		line := v.Original[issue.Index].Ref.Name + " · " + issue.Reason
		switch {
		case issue.Pick < 0:
			line += " → Skipped"
		case issue.Pick > 0:
			item := issue.Choices[issue.Pick-1]
			line += " → " + item.Ref.Name + " (" + string(item.Ref.Source.Kind) + ")"
		}
		if start+i == v.Index {
			line = "▶ " + line
		}
		rows = append(rows, line)
	}
	return ui.RenderWrappedControls("QUEUE PREFLIGHT", rows, m.Width, footer)
}
