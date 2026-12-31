package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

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
	state, err := readQueueState(path)
	return path, state, err
}

func readQueueState(path string) (queueState, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return queueState{}, nil
	}
	if err != nil {
		return queueState{}, fmt.Errorf("read media queue: %w", err)
	}
	var state queueState
	data = []byte(strings.TrimSpace(string(data)))
	if len(data) > 0 && (data[0] == '[' || string(data) == "null") {
		err = json.Unmarshal(data, &state.Upcoming)
	} else {
		err = json.Unmarshal(data, &state)
	}
	if err != nil {
		return queueState{}, fmt.Errorf("decode media queue: %w", err)
	}
	return state, nil
}

func (m *model) replaceMediaQueue(items []source.MediaItem) bool {
	return m.replaceQueueState(items, m.SkippedMedia)
}

func (m *model) replaceQueueState(items []source.MediaItem, skipped []skippedMedia) bool {
	if m.MediaQueuePath != "" {
		err := withStateLock(m.MediaQueuePath, func() error {
			current, err := readQueueState(m.MediaQueuePath)
			if err != nil {
				return err
			}
			if !sameQueue(current, queueState{Upcoming: m.MediaQueue, Skipped: m.SkippedMedia}) {
				m.MediaQueue, m.SkippedMedia = current.Upcoming, current.Skipped
				return errStateChanged
			}
			return saveStateJSON(m.MediaQueuePath, queueState{Upcoming: items, Skipped: skipped})
		})
		if err != nil {
			m.PlaybackStatus = "Save media queue: " + err.Error() + ". Review the current queue and retry."
			return false
		}
	}
	m.MediaQueue, m.SkippedMedia = items, skipped
	return true
}

func sameQueue(a, b queueState) bool {
	return slices.EqualFunc(a.Upcoming, b.Upcoming, func(x, y source.MediaItem) bool { return reflect.DeepEqual(x, y) }) &&
		slices.EqualFunc(a.Skipped, b.Skipped, func(x, y skippedMedia) bool { return reflect.DeepEqual(x, y) })
}

func (m *model) refreshMediaQueue() bool {
	if m.MediaQueuePath == "" {
		return true
	}
	current, err := readQueueState(m.MediaQueuePath)
	if err != nil {
		m.PlaybackStatus = "Read media queue: " + err.Error()
		return false
	}
	m.MediaQueue, m.SkippedMedia = current.Upcoming, current.Skipped
	return true
}

func (m *model) takeQueueHead() (source.MediaItem, bool, error) {
	var item source.MediaItem
	skipped := false
	take := func(current queueState) error {
		if len(current.Upcoming) > 0 {
			item = current.Upcoming[0]
			current.Upcoming = current.Upcoming[1:]
			if _, err := m.mediaPlaybackAddress(item); err != nil {
				current.Skipped = append(slices.Clone(current.Skipped), skippedMedia{Item: item, Reason: err.Error()})
				skipped = true
			}
			if m.MediaQueuePath != "" {
				if err := saveStateJSON(m.MediaQueuePath, current); err != nil {
					return err
				}
			}
		}
		m.MediaQueue, m.SkippedMedia = current.Upcoming, current.Skipped
		return nil
	}
	if m.MediaQueuePath == "" {
		err := take(queueState{Upcoming: m.MediaQueue, Skipped: m.SkippedMedia})
		return item, skipped, err
	}
	err := withStateLock(m.MediaQueuePath, func() error {
		current, err := readQueueState(m.MediaQueuePath)
		if err != nil {
			return err
		}
		return take(current)
	})
	return item, skipped, err
}

func (m *model) recordFailedQueuePlayback(item source.MediaItem, reason string) bool {
	*m = m.notePlaybackIncident(time.Now(), incidentQueueSkip, time.Time{})
	entry := skippedMedia{Item: item, Reason: reason}
	if m.MediaQueuePath == "" {
		m.SkippedMedia = append(slices.Clone(m.SkippedMedia), entry)
		return true
	}
	err := withStateLock(m.MediaQueuePath, func() error {
		current, err := readQueueState(m.MediaQueuePath)
		if err != nil {
			return err
		}
		current.Skipped = append(current.Skipped, entry)
		if err := saveStateJSON(m.MediaQueuePath, current); err != nil {
			return err
		}
		m.MediaQueue, m.SkippedMedia = current.Upcoming, current.Skipped
		return nil
	})
	if err != nil {
		m.PlaybackStatus = "Save skipped item: " + err.Error()
		*m = m.notePlaybackIncident(time.Now(), incidentQueueStorage, time.Time{})
	}
	return err == nil
}

func (m model) queueMediaGroup(items []source.MediaItem, next bool) model {
	for _, item := range items {
		if _, err := m.mediaPlaybackAddress(item); err != nil {
			m.PlaybackStatus = safeDiagnostic(err.Error())
			return m
		}
	}
	if len(items) > 1 {
		group := rand.Text()
		items = slices.Clone(items)
		for i := range items {
			items[i].QueueGroup = group
		}
	}
	queue := append(slices.Clone(m.MediaQueue), items...)
	if next {
		queue = append(slices.Clone(items), m.MediaQueue...)
	}
	if len(items) > 0 && m.replaceMediaQueue(queue) {
		m.PlaybackStatus = fmt.Sprintf("Queued %d items.", len(items))
		if next {
			m.PlaybackStatus = fmt.Sprintf("Playing next · %d items", len(items))
		}
	}
	return m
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
	return m.claimQueue(false, func(m model, owner queueOwner) model {
		if (owner.ID != m.QueueOwnerID || owner.AwaitingStart) && owner.Item.Valid() {
			return m.resumeQueueOwner(owner)
		}
		return m.playOwnedQueue()
	})
}

func (m model) playOwnedQueue() model {
	skipped := 0
	interlude := m.RadioInterlude
	if m.CurrentStationID != "" {
		interlude = radioInterlude{StationID: m.CurrentStationID, Intent: m.ActiveIntent, Show: m.interludeShow(time.Now())}
		if m.DJSet.active() {
			interlude.Set = m.currentDJSetProgress(time.Now())
		}
	}
	for {
		item, unavailable, err := m.takeQueueHead()
		if err != nil {
			m.PlaybackStatus = "Read or advance media queue: " + err.Error()
			return m
		}
		if unavailable {
			skipped++
			continue
		}
		if !item.Valid() {
			break
		}
		next, started := m.loadSourceMediaForQueue(item, interlude.Set.valid())
		m = next
		if started {
			m.PlayingFromQueue = true
			interlude.Ready = false
			if interlude.StationID != "" {
				m = m.storeRadioInterlude(interlude)
			}
			if skipped > 0 {
				m.PlaybackStatus = fmt.Sprintf("Skipped %d unavailable queue entries. %s", skipped, m.PlaybackStatus)
			}
			return m
		}
		reason := m.PlaybackStatus
		if !m.recordFailedQueuePlayback(item, reason) {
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
	case "H":
		return m.takeOverQueue()
	case "esc":
		m.MediaQueueOpen = false
	case "s":
		if len(m.MediaQueue) > 0 {
			return m.openNamedQueues("name")
		}
	case "g":
		return m.openSmartQueues()
	case "x":
		return m.openQueuePreflight()
	case "b":
		return m.openNamedQueues("browse")
	case "up", "k":
		m.MediaQueueIndex = max(0, index-1)
	case "down", "j":
		m.MediaQueueIndex = min(index+1, max(0, len(m.MediaQueue)-1))
	case "d":
		if len(m.MediaQueue) > 0 {
			before := slices.Clone(m.MediaQueue)
			if m.replaceMediaQueue(slices.Delete(slices.Clone(before), index, index+1)) {
				m.QueueUndo = queueRemovalUndo{before, slices.Clone(m.MediaQueue), time.Now().Add(undoWindow)}
				m.MediaQueueIndex = min(index, max(0, len(m.MediaQueue)-1))
				m.PlaybackStatus = "Removed from queue. Press u to undo."
			}
		}
	case "u":
		return m.undoQueueRemoval()
	case "{", "}", "D":
		return m.editQueueGroup(index, key)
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
	footer := "enter play • [/] reorder • d remove • tab skipped • H take over • esc back"
	if m.Height <= 0 || m.Height > 9 {
		footer = "s save • b named • g smart • x preflight • l relink • {/} move group • D remove group • " + footer
	} else {
		footer = "↵ play • [/] move • d remove • u undo • x check • tab skip • H take over • esc back"
	}
	current := m.SourceMedia
	if m.PendingMedia.Valid() {
		current = m.PendingMedia
	}
	if current.Valid() {
		rows = append(rows, "Current  "+current.Ref.Name)
	}
	if m.QueueOwnerID != "" && m.MediaQueuePath != "" {
		owner, _ := readOptionalJSON[queueOwner](m.queueOwnerPath())
		if owner.ID != "" && time.Since(owner.Updated) < 12*time.Second {
			label := "Playback owner · this terminal"
			if owner.ID != m.QueueOwnerID {
				label = "Playback owner · another terminal"
			}
			rows = append(rows, label)
		}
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
	if m.PlayingFromQueue {
		var moved bool
		m, moved = m.syncQueueOwner(m.LastPlayback, time.Now())
		if moved {
			return m, true
		}
	}
	fromQueue, pending := m.PlayingFromQueue, m.PendingEntryID == end.RootID
	bookmark := m.SavedTrackPlayback
	book := m.PlayingBook
	failure := m.sourceMediaFailure(item, classifyMediaFailure(end.FileError))
	offset := max(m.PendingMediaOffset, m.mediaPosition(item))
	if end.Reason == "error" {
		m = m.notePlaybackIncident(time.Now(), incidentForFailure(failure), m.PendingSince)
		if next, retried := m.retryFiniteMedia(item, failure, time.Now()); retried {
			return next, true
		}
	}
	if end.Reason == "error" || end.Reason == "eof" && pending && !end.Played {
		m = m.notePlaybackIncident(time.Now(), incidentFailed, m.PendingSince)
	} else if pending && end.Reason == "eof" && end.Played {
		m = m.notePlaybackIncident(time.Now(), incidentConfirm, m.PendingSince)
	}
	m = m.clearLoadedPlayback()
	if m.MixedStage.Active && !fromQueue && m.SleepTimer.RootID != end.RootID && (end.Reason == "eof" || end.Reason == "error") {
		if end.Reason == "eof" && (end.Played || !pending) {
			m = m.storeMediaPosition(item, 0)
		}
		next, _ := m.playNextMixedStageItem(time.Now())
		return next, true
	}
	if bookmark != nil && (end.Reason == "error" || end.Reason == "eof" && pending && !end.Played) {
		return m.offerSavedAlternatesAt(bookmark, offset), true
	}
	if fromQueue && (end.Reason == "error" || end.Reason == "eof" && pending && !end.Played) {
		if !m.recordFailedQueuePlayback(item, "Playback failed to produce audio ("+string(failure)+").") {
			return m, true
		}
	}
	switch end.Reason {
	case "eof":
		if end.Played || !pending {
			if len(book.Items) > 0 {
				m = m.completeBookPart(book)
			}
			m = m.storeMediaPosition(item, 0)
			if item.Ref.Source.Kind == source.KindPodcast {
				m.setEpisodeStatus(item, episodeFinished)
			}
		}
		if m.SleepTimer.RootID == end.RootID {
			m.SleepTimer = sleepTimer{Open: m.SleepTimer.Open}
			m = m.clearRadioInterlude()
			m.PlaybackStatus = "Sleep timer stopped playback."
		} else if len(book.Items) > 0 {
			if pending && !end.Played {
				m.PlaybackStatus = "Could not start this audiobook part. Its place is saved."
				return m, true
			}
			book.Index++
			if book.Index < len(book.Items) {
				var started bool
				m, started = m.loadBookPart(book, false)
				if !started {
					m = m.persistBookPart(book)
				}
			} else {
				m.PlaybackStatus = "Audiobook finished."
				m = m.persistBookPart(book)
			}
		} else {
			m = m.playNextQueuedMedia()
		}
	case "error":
		if len(book.Items) > 0 {
			m.PlaybackStatus = "Could not play this audiobook part. Its place is saved."
			return m, true
		}
		if len(m.MediaQueue) == 0 {
			m.PlaybackStatus = "Could not play " + item.Ref.Name + " (" + string(failure) + ")."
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
	const footer = "r return to queue • d remove • tab queue • H take over • esc back"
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

func queueGroupBounds(items []source.MediaItem, index int) (int, int) {
	start, end := index, index+1
	group := items[index].QueueGroup
	if group == "" {
		return start, end
	}
	for start > 0 && items[start-1].QueueGroup == group {
		start--
	}
	for end < len(items) && items[end].QueueGroup == group {
		end++
	}
	return start, end
}

func (m model) editQueueGroup(index int, key string) model {
	if len(m.MediaQueue) == 0 {
		return m
	}
	before := slices.Clone(m.MediaQueue)
	start, end := queueGroupBounds(before, index)
	switch key {
	case "D":
		if m.replaceMediaQueue(slices.Delete(slices.Clone(before), start, end)) {
			m.MediaQueueIndex = min(start, max(0, len(m.MediaQueue)-1))
			m.QueueUndo = queueRemovalUndo{before, slices.Clone(m.MediaQueue), time.Now().Add(undoWindow)}
			m.PlaybackStatus = "Queue group removed. Press u to undo."
		}
	case "{":
		if start == 0 {
			return m
		}
		target, _ := queueGroupBounds(before, start-1)
		next := slices.Concat(before[:target], before[start:end], before[target:start], before[end:])
		if m.replaceMediaQueue(next) {
			m.MediaQueueIndex = target
		}
	case "}":
		if end == len(before) {
			return m
		}
		_, target := queueGroupBounds(before, end)
		next := slices.Concat(before[:start], before[end:target], before[start:end], before[target:])
		if m.replaceMediaQueue(next) {
			m.MediaQueueIndex = start + target - end
		}
	}
	return m
}
