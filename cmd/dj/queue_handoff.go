package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type queueOwner struct {
	ID       string
	Item     source.MediaItem
	Position time.Duration
	Updated  time.Time
}

func (m model) queueOwnerPath() string { return m.MediaQueuePath + ".playback.json" }

func (m model) claimQueue(force bool, run func(model, queueOwner) model) model {
	if m.QueueOwnerID == "" || m.MediaQueuePath == "" {
		return run(m, queueOwner{})
	}
	path := m.queueOwnerPath()
	err := withStateLock(path, func() error {
		owner, err := readOptionalJSON[queueOwner](path)
		if err != nil {
			return err
		}
		if !force && owner.ID != "" && owner.ID != m.QueueOwnerID && time.Since(owner.Updated) < 12*time.Second {
			return fmt.Errorf("another terminal owns queue playback; use H in the queue to take over")
		}
		if err := saveStateJSON(path, queueOwner{ID: m.QueueOwnerID, Item: owner.Item, Position: owner.Position, Updated: time.Now()}); err != nil {
			return err
		}
		m = run(m, owner)
		next := queueOwner{ID: m.QueueOwnerID, Updated: time.Now()}
		if m.PlayingFromQueue {
			next.Item = m.PendingMedia
			next.Position = m.PendingMediaOffset
			if !next.Item.Valid() {
				next.Item, next.Position = m.SourceMedia, m.LastPlayback.Position
			}
		} else if force && owner.ID != m.QueueOwnerID && owner.Item.Valid() {
			next = owner
		} else {
			next.ID = ""
		}
		return saveStateJSON(path, next)
	})
	if err != nil {
		m.PlaybackStatus = err.Error()
	}
	return m
}

func (m model) takeOverQueue() model {
	return m.claimQueue(true, func(m model, owner queueOwner) model {
		if owner.ID == m.QueueOwnerID && m.PlayingFromQueue {
			m.PlaybackStatus = "This terminal already owns queue playback."
			return m
		}
		if !owner.Item.Valid() {
			return m.playOwnedQueue()
		}
		next, started := m.loadSourceMediaForQueue(owner.Item, false)
		if started {
			next.PlayingFromQueue = true
			next.PendingMediaOffset = owner.Position
			next.MediaQueueOpen = false
		}
		return next
	})
}

func (m model) syncQueueOwner(snapshot playbackSnapshot, now time.Time) (model, bool) {
	if !m.PlayingFromQueue || m.QueueOwnerID == "" || m.MediaQueuePath == "" {
		return m, false
	}
	path := m.queueOwnerPath()
	replaced := false
	err := withStateLock(path, func() error {
		owner, err := readOptionalJSON[queueOwner](path)
		if err != nil {
			return err
		}
		if owner.ID != m.QueueOwnerID {
			replaced = true
			return nil
		}
		if now.Sub(owner.Updated) < 2*time.Second {
			return nil
		}
		if m.SourceMedia.Valid() && snapshot.Valid && snapshot.RootID == m.PlayingEntryID && m.PlayingEntryID != 0 {
			owner.Item, owner.Position = m.SourceMedia, snapshot.Position
		}
		owner.Updated = now
		return saveStateJSON(path, owner)
	})
	if err != nil {
		m.PlaybackStatus = "Queue ownership: " + safeDiagnostic(err.Error())
	}
	if replaced {
		if m.Player != nil {
			_ = m.Player.Stop()
		}
		m = m.clearLoadedPlayback()
		m.PlaybackStatus = "Queue playback moved to another terminal."
	}
	return m, replaced
}
