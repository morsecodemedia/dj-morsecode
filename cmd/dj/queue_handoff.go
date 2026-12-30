package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type queueOwner struct {
	ID            string
	Item          source.MediaItem
	Position      time.Duration
	Updated       time.Time
	HandoffTo     string    `json:",omitempty"`
	HandoffAt     time.Time `json:",omitempty"`
	AwaitingStart bool      `json:",omitempty"`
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
		stale := owner.ID != "" && time.Since(owner.Updated) >= queueOwnerTimeout
		if !force && owner.ID != "" && owner.ID != m.QueueOwnerID && !stale {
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
		} else if (owner.ID != m.QueueOwnerID || owner.AwaitingStart) && owner.Item.Valid() {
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

const queueOwnerTimeout = 12 * time.Second

func (m model) takeOverQueue() model {
	if m.QueueOwnerID == "" || m.MediaQueuePath == "" {
		return m.acceptQueueHandoff()
	}
	path := m.queueOwnerPath()
	wait := false
	now := time.Now()
	err := withStateLock(path, func() error {
		owner, err := readOptionalJSON[queueOwner](path)
		if err != nil {
			return err
		}
		if owner.ID == "" || owner.ID == m.QueueOwnerID || now.Sub(owner.Updated) >= queueOwnerTimeout {
			return nil
		}
		if owner.HandoffTo != "" && owner.HandoffTo != m.QueueOwnerID && now.Sub(owner.HandoffAt) < queueOwnerTimeout {
			return fmt.Errorf("a different terminal already requested queue handoff")
		}
		owner.HandoffTo, owner.HandoffAt = m.QueueOwnerID, now
		wait = true
		return saveStateJSON(path, owner)
	})
	if err != nil {
		m.PlaybackStatus = safeDiagnostic(err.Error())
		return m
	}
	if !wait {
		return m.acceptQueueHandoff()
	}
	m.QueueHandoffPending = true
	m.PlaybackStatus = "Waiting for the other terminal to hand off queue playback."
	return m
}

func (m model) refreshQueueHandoff(now time.Time) model {
	if !m.QueueHandoffPending {
		return m
	}
	owner, err := readOptionalJSON[queueOwner](m.queueOwnerPath())
	if err != nil {
		m.PlaybackStatus = safeDiagnostic(err.Error())
		return m
	}
	if owner.ID == m.QueueOwnerID || owner.ID == "" || (owner.HandoffTo == m.QueueOwnerID && now.Sub(owner.Updated) >= queueOwnerTimeout) {
		m.QueueHandoffPending = false
		return m.acceptQueueHandoff()
	}
	if owner.HandoffTo != m.QueueOwnerID {
		m.QueueHandoffPending = false
		m.PlaybackStatus = "Queue handoff expired. Request it again from the queue."
	}
	return m
}

func (m model) acceptQueueHandoff() model {
	return m.claimQueue(false, func(m model, owner queueOwner) model {
		if owner.ID == m.QueueOwnerID && m.PlayingFromQueue {
			m.PlaybackStatus = "This terminal already owns queue playback."
			return m
		}
		return m.resumeQueueOwner(owner)
	})
}

func (m model) resumeQueueOwner(owner queueOwner) model {
	if !owner.Item.Valid() {
		return m.playOwnedQueue()
	}
	next, started := m.loadSourceMediaForQueue(owner.Item, false)
	if started {
		next.PlayingFromQueue = true
		next.PendingMediaOffset = max(0, owner.Position)
		if saved, err := readRadioInterlude(m.MediaQueuePath); err == nil && saved.Interlude.StationID != "" {
			next.RadioInterlude, next.RadioInterludeRevision = saved.Interlude, saved.Revision
		}
		next.MediaQueueOpen = false
	}
	return next
}

func (m model) syncQueueOwner(snapshot playbackSnapshot, now time.Time) (model, bool) {
	if !m.PlayingFromQueue || m.QueueOwnerID == "" || m.MediaQueuePath == "" {
		return m, false
	}
	path := m.queueOwnerPath()
	replaced, stopped := false, false
	err := withStateLock(path, func() error {
		owner, err := readOptionalJSON[queueOwner](path)
		if err != nil {
			return err
		}
		if owner.ID != m.QueueOwnerID {
			replaced = true
			return nil
		}
		if owner.HandoffTo != "" && now.Sub(owner.HandoffAt) < queueOwnerTimeout {
			if m.SourceMedia.Valid() && snapshot.Valid && snapshot.RootID == m.PlayingEntryID && m.PlayingEntryID != 0 {
				owner.Item, owner.Position = m.SourceMedia, snapshot.Position
			}
			if m.Player != nil {
				if err := m.Player.Stop(); err != nil {
					return err
				}
				stopped = true
			}
			next := queueOwner{ID: owner.HandoffTo, Item: owner.Item, Position: owner.Position, Updated: now, AwaitingStart: true}
			if err := saveStateJSON(path, next); err != nil {
				return err
			}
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
		if m.Player != nil && !stopped {
			_ = m.Player.Stop()
		}
		m = m.clearLoadedPlayback()
		m.PlaybackStatus = "Queue playback moved to another terminal."
	}
	return m, replaced
}
