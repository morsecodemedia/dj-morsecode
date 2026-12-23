package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type continueListeningView struct {
	Open   bool
	Index  int
	Status string
	Items  []source.MediaItem
}

func (m model) unfinishedMedia() []source.MediaItem {
	type candidate struct {
		item    source.MediaItem
		updated time.Time
	}
	byKey := make(map[string]candidate)
	add := func(item source.MediaItem, when time.Time) {
		if !item.Valid() || !isSpokenWord(item) || m.mediaPosition(item) <= 0 ||
			item.Ref.Source.Kind == source.KindPodcast && m.episodeState(item) == episodeFinished {
			return
		}
		key := progressKey(item)
		if !byKey[key].item.Valid() || when.After(byKey[key].updated) {
			byKey[key] = candidate{item, when}
		}
	}
	for _, entry := range m.listeningEntries() {
		if entry.Kind == history.KindMedia {
			add(entry.Media, entry.PlayedAt)
		}
	}
	for _, record := range m.EpisodeRecords {
		add(record.Item, record.Updated)
	}
	var items []candidate
	for _, entry := range byKey {
		items = append(items, entry)
	}
	slices.SortFunc(items, func(a, b candidate) int {
		if n := b.updated.Compare(a.updated); n != 0 {
			return n
		}
		return cmp.Compare(progressKey(a.item), progressKey(b.item))
	})
	result := make([]source.MediaItem, 0, len(items))
	for _, entry := range items {
		result = append(result, entry.item)
	}
	return result
}

func (m model) openContinueListening() model {
	m = m.leaveCommandMode()
	m.ContinueListening = continueListeningView{Open: true, Items: m.unfinishedMedia()}
	return m
}

func (m model) updateContinueListening(key string) model {
	v := &m.ContinueListening
	switch key {
	case "esc":
		v.Open = false
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Items)-1))
	case "enter":
		if len(v.Items) > 0 {
			next, ok := m.resumeMedia(v.Items[v.Index])
			if ok {
				next.ContinueListening.Open = false
			} else {
				next.ContinueListening.Status = next.PlaybackStatus
			}
			return next
		}
	}
	return m
}

func (m model) renderContinueListening() string {
	v := m.ContinueListening
	const footer = "enter resume • ↑/↓ select • esc"
	var rows []string
	if len(v.Items) == 0 {
		rows = append(rows, "No podcasts or audiobooks with a saved position.")
	}
	count := m.visibleListRows(footer, 1)
	start := min(max(0, v.Index-count/2), max(0, len(v.Items)-count))
	for i, item := range v.Items[start:min(start+count, len(v.Items))] {
		label := item.Title
		if label == "" {
			label = item.Ref.Name
		}
		label = fmt.Sprintf("%s · %s", label, m.mediaPosition(item).Round(time.Second))
		if start+i == v.Index {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("CONTINUE LISTENING", rows, m.Width, footer)
}
