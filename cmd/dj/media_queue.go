package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type skippedMedia struct {
	Item   source.MediaItem
	Reason string
}

type queueState struct {
	Upcoming []source.MediaItem `json:"upcoming"`
	Skipped  []skippedMedia     `json:"skipped,omitempty"`
}

func openMediaQueue() (string, []source.MediaItem, error) {
	path, state, err := openQueueState()
	return path, state.Upcoming, err
}

func openQueueState() (string, queueState, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", queueState{}, err
	}
	path := filepath.Join(dir, "dj-morsecode", "media-queue.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, queueState{}, nil
	}
	if err != nil {
		return "", queueState{}, fmt.Errorf("read media queue: %w", err)
	}
	var state queueState
	data = []byte(strings.TrimSpace(string(data)))
	if len(data) > 0 && (data[0] == '[' || string(data) == "null") {
		err = json.Unmarshal(data, &state.Upcoming)
	} else {
		err = json.Unmarshal(data, &state)
	}
	if err != nil {
		return "", queueState{}, fmt.Errorf("decode media queue: %w", err)
	}
	return path, state, nil
}

func (m *model) replaceMediaQueue(items []source.MediaItem) bool {
	return m.replaceQueueState(items, m.SkippedMedia)
}

func (m *model) replaceQueueState(items []source.MediaItem, skipped []skippedMedia) bool {
	if m.MediaQueuePath != "" {
		if err := saveStateJSON(m.MediaQueuePath, queueState{Upcoming: items, Skipped: skipped}); err != nil {
			m.PlaybackStatus = "Save media queue: " + err.Error()
			return false
		}
	}
	m.MediaQueue, m.SkippedMedia = items, skipped
	return true
}

func (m *model) recordSkippedMedia(items []source.MediaItem, item source.MediaItem, reason string) bool {
	return m.replaceQueueState(items, append(slices.Clone(m.SkippedMedia), skippedMedia{Item: item, Reason: reason}))
}

func (m model) enqueueMedia(item source.MediaItem) model {
	if _, err := m.mediaPlaybackAddress(item); err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	if m.replaceMediaQueue(append(slices.Clone(m.MediaQueue), item)) {
		m.PlaybackStatus = "Queued " + item.Ref.Name + "."
	}
	return m
}

func (m model) playNextQueuedMedia() model {
	skipped := 0
	interlude := m.RadioInterlude
	if m.CurrentStationID != "" {
		interlude = radioInterlude{StationID: m.CurrentStationID, Intent: m.ActiveIntent}
	}
	for len(m.MediaQueue) > 0 {
		item := m.MediaQueue[0]
		if _, err := m.mediaPlaybackAddress(item); err != nil {
			if !m.recordSkippedMedia(m.MediaQueue[1:], item, err.Error()) {
				return m
			}
			skipped++
			continue
		}
		if !m.replaceMediaQueue(m.MediaQueue[1:]) {
			return m
		}
		next, started := m.loadSourceMedia(item)
		m = next
		if started {
			m.PlayingFromQueue = true
			interlude.Ready = false
			m.RadioInterlude = interlude
			if skipped > 0 {
				m.PlaybackStatus = fmt.Sprintf("Skipped %d unavailable queue entries. %s", skipped, m.PlaybackStatus)
			}
			return m
		}
		reason := m.PlaybackStatus
		if !m.recordSkippedMedia(m.MediaQueue, item, reason) {
			return m
		}
		skipped++
	}
	if skipped > 0 {
		m.PlaybackStatus = "No queued items could be opened. Press Tab for skipped items."
	}
	return m.finishRadioInterlude()
}

func (m model) updateMediaQueue(key string) model {
	if key == "tab" {
		m.SkippedQueueOpen = !m.SkippedQueueOpen
		m.MediaQueueIndex = 0
		return m
	}
	if m.SkippedQueueOpen {
		return m.updateSkippedQueue(key)
	}
	index := min(m.MediaQueueIndex, max(0, len(m.MediaQueue)-1))
	switch key {
	case "esc":
		m.MediaQueueOpen = false
	case "s":
		if len(m.MediaQueue) > 0 {
			return m.openNamedQueues("name")
		}
	case "g":
		return m.openSmartQueues()
	case "b":
		return m.openNamedQueues("browse")
	case "up", "k":
		m.MediaQueueIndex = max(0, index-1)
	case "down", "j":
		m.MediaQueueIndex = min(index+1, max(0, len(m.MediaQueue)-1))
	case "d":
		if len(m.MediaQueue) > 0 && m.replaceMediaQueue(slices.Delete(slices.Clone(m.MediaQueue), index, index+1)) {
			m.MediaQueueIndex = min(index, max(0, len(m.MediaQueue)-1))
		}
	case "[", "]":
		target := index - 1
		if key == "]" {
			target = index + 1
		}
		if target >= 0 && target < len(m.MediaQueue) {
			items := slices.Clone(m.MediaQueue)
			items[index], items[target] = items[target], items[index]
			if m.replaceMediaQueue(items) {
				m.MediaQueueIndex = target
			}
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
	if m.NamedQueues.Mode != "" {
		return m.renderNamedQueues()
	}
	if m.SkippedQueueOpen {
		return m.renderSkippedQueue()
	}
	var rows []string
	footer := "enter play • [/] reorder • d remove • tab skipped • esc back"
	if m.Height <= 0 || m.Height > 9 {
		footer = "s save • b named queues • g smart queues • " + footer
	} else {
		footer = "b named • s save • " + footer
	}
	current := m.SourceMedia
	if m.PendingMedia.Valid() {
		current = m.PendingMedia
	}
	if current.Valid() {
		rows = append(rows, "Current  "+current.Ref.Name)
	}
	reserved := len(rows)
	if m.PlaybackStatus != "" {
		reserved++
	}
	rows = append(rows, mediaRows(m.MediaQueue, m.MediaQueueIndex, m.visibleListRows(footer, reserved), true)...)
	if len(m.MediaQueue) == 0 {
		rows = append(rows, "Queue empty. Press a in a media picker to add an item.")
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderWrappedControls("MEDIA QUEUE", rows, m.Width, footer)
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

func (m *model) confirmMedia(item source.MediaItem) {
	if item.Ref.Source.Kind == source.KindPodcast {
		m.setEpisodeStatus(item, episodeStarted)
	}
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
	fromQueue, pending := m.PlayingFromQueue, m.PendingEntryID == end.RootID
	bookmark := m.SavedTrackPlayback
	m = m.clearLoadedPlayback()
	if bookmark != nil && (end.Reason == "error" || end.Reason == "eof" && pending && !end.Played) {
		return m.offerSavedAlternates(bookmark), true
	}
	if fromQueue && (end.Reason == "error" || end.Reason == "eof" && pending && !end.Played) {
		if !m.recordSkippedMedia(m.MediaQueue, item, "Playback failed to produce audio.") {
			return m, true
		}
	}
	switch end.Reason {
	case "eof":
		if end.Played || !pending {
			m = m.storeMediaPosition(item, 0)
			if item.Ref.Source.Kind == source.KindPodcast {
				m.setEpisodeStatus(item, episodeFinished)
			}
		}
		if m.SleepTimer.RootID == end.RootID {
			m.SleepTimer = sleepTimer{Open: m.SleepTimer.Open}
			m = m.clearRadioInterlude()
			m.PlaybackStatus = "Sleep timer stopped playback."
		} else {
			m = m.playNextQueuedMedia()
		}
	case "error":
		if len(m.MediaQueue) == 0 {
			m.PlaybackStatus = "Could not play " + item.Ref.Name + "."
			if fromQueue {
				m.PlaybackStatus += " See skipped items in the media queue."
				m = m.finishRadioInterlude()
			}
		} else {
			m = m.playNextQueuedMedia()
		}
	}
	return m, true
}

func (m model) updateSkippedQueue(key string) model {
	index := min(m.MediaQueueIndex, max(0, len(m.SkippedMedia)-1))
	switch key {
	case "esc":
		m.MediaQueueOpen, m.SkippedQueueOpen = false, false
	case "up", "k":
		m.MediaQueueIndex = max(0, index-1)
	case "down", "j":
		m.MediaQueueIndex = min(index+1, max(0, len(m.SkippedMedia)-1))
	case "r", "d":
		if len(m.SkippedMedia) == 0 {
			return m
		}
		items := m.MediaQueue
		if key == "r" {
			item := m.SkippedMedia[index].Item
			if _, err := m.mediaPlaybackAddress(item); err != nil {
				m.PlaybackStatus = err.Error()
				return m
			}
			items = append(slices.Clone(items), item)
		}
		if m.replaceQueueState(items, slices.Delete(slices.Clone(m.SkippedMedia), index, index+1)) {
			m.MediaQueueIndex = min(index, max(0, len(m.SkippedMedia)-1))
			m.PlaybackStatus = ""
			if key == "r" {
				m.PlaybackStatus = "Moved back to the queue."
			}
		}
	}
	return m
}

func (m model) renderSkippedQueue() string {
	const footer = "r return to queue • d remove • tab queue • esc back"
	index := min(m.MediaQueueIndex, max(0, len(m.SkippedMedia)-1))
	reserved := 1
	if m.PlaybackStatus != "" {
		reserved++
	}
	count := m.visibleListRows(footer, reserved)
	start := min(max(0, index-count/2), max(0, len(m.SkippedMedia)-count))
	var rows []string
	for i, skipped := range m.SkippedMedia[start:min(len(m.SkippedMedia), start+count)] {
		name := skipped.Item.Ref.Name
		if start+i == index {
			name = "▶ " + name
		}
		rows = append(rows, name)
	}
	if len(rows) == 0 {
		rows = append(rows, "No skipped items.")
	} else {
		rows = append(rows, m.SkippedMedia[index].Reason)
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	return ui.RenderWrappedControls("SKIPPED MEDIA", rows, m.Width, footer)
}
