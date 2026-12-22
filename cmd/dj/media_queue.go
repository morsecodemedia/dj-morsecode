package main

import (
	"fmt"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) enqueueMedia(item source.MediaItem) model {
	if _, err := m.mediaPlaybackAddress(item); err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	m.MediaQueue = append(slices.Clone(m.MediaQueue), item)
	m.PlaybackStatus = "Queued " + item.Ref.Name + "."
	return m
}

func (m model) playNextQueuedMedia() model {
	skipped := 0
	for len(m.MediaQueue) > 0 {
		item := m.MediaQueue[0]
		m.MediaQueue = m.MediaQueue[1:]
		next, started := m.loadSourceMedia(item)
		m = next
		if started {
			if skipped > 0 {
				m.PlaybackStatus = fmt.Sprintf("Skipped %d unavailable queue entries. %s", skipped, m.PlaybackStatus)
			}
			return m
		}
		skipped++
	}
	if skipped > 0 {
		m.PlaybackStatus = "No queued items could be opened. " + m.PlaybackStatus
	}
	return m
}

func (m model) updateMediaQueue(key string) model {
	index := min(m.MediaQueueIndex, max(0, len(m.MediaQueue)-1))
	switch key {
	case "esc":
		m.MediaQueueOpen = false
	case "up", "k":
		m.MediaQueueIndex = max(0, index-1)
	case "down", "j":
		m.MediaQueueIndex = min(index+1, max(0, len(m.MediaQueue)-1))
	case "d":
		if len(m.MediaQueue) > 0 {
			m.MediaQueue = slices.Delete(slices.Clone(m.MediaQueue), index, index+1)
			m.MediaQueueIndex = min(index, max(0, len(m.MediaQueue)-1))
		}
	case "[", "]":
		target := index - 1
		if key == "]" {
			target = index + 1
		}
		if target >= 0 && target < len(m.MediaQueue) {
			m.MediaQueue = slices.Clone(m.MediaQueue)
			m.MediaQueue[index], m.MediaQueue[target] = m.MediaQueue[target], m.MediaQueue[index]
			m.MediaQueueIndex = target
		}
	case "enter":
		if m.SourceMedia.Valid() || m.PendingMedia.Valid() {
			m.PlaybackStatus = "The queue will advance when the current item ends."
		} else if len(m.MediaQueue) > 0 {
			m = m.playNextQueuedMedia()
			if m.PendingMedia.Valid() {
				m.MediaQueueOpen = false
			}
		}
	}
	return m
}

func (m model) renderMediaQueue() string {
	var rows []string
	current := m.SourceMedia
	if m.PendingMedia.Valid() {
		current = m.PendingMedia
	}
	if current.Valid() {
		rows = append(rows, "Current  "+current.Ref.Name)
	}
	rows = append(rows, mediaRows(m.MediaQueue, m.MediaQueueIndex, max(1, m.infoListRows()-2), true)...)
	if len(m.MediaQueue) == 0 {
		rows = append(rows, "Queue empty. Press a in a media picker to add an item.")
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderInfoList("MEDIA QUEUE", rows, m.Width, "enter play next • [/] reorder • d remove • esc back")
}

func mediaRows(items []source.MediaItem, selected, count int, numbered bool) []string {
	selected = min(selected, max(0, len(items)-1))
	start := min(max(0, selected-count/2), max(0, len(items)-count))
	var rows []string
	for i, item := range items[start:min(len(items), start+count)] {
		label := item.Ref.Name
		if numbered {
			label = fmt.Sprintf("%d. %s", start+i+1, label)
		}
		if start+i == selected {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	return rows
}

func (m model) confirmMedia(item source.MediaItem) {
	if m.ObservationService != nil {
		m.ObservationService.ResetMedia()
	}
	m.observeMedia(item)
}

func (m model) reconcileMediaEnd(snapshot playbackSnapshot) (model, bool) {
	end := snapshot.MediaEnd
	if end.RootID == 0 || snapshot.RootID != 0 || !snapshot.IsIdle {
		return m, false
	}
	item := m.SourceMedia
	if end.RootID == m.PendingEntryID && m.PendingMedia.Valid() {
		item = m.PendingMedia
		if end.Reason == "eof" && end.Played {
			if item.Ref.Source.Kind == source.KindLocal {
				item.Artist, item.Title = localTrackInfo(item, snapshot)
			}
			m.confirmMedia(item)
		}
	} else if end.RootID != m.PlayingEntryID || !item.Valid() {
		return m, false
	}
	m = m.clearLoadedPlayback()
	switch end.Reason {
	case "eof":
		m = m.playNextQueuedMedia()
	case "error":
		if len(m.MediaQueue) == 0 {
			m.PlaybackStatus = "Could not play " + item.Ref.Name + "."
		} else {
			m = m.playNextQueuedMedia()
		}
	}
	return m, true
}
