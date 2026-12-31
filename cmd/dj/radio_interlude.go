package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type radioInterlude struct {
	StationID string
	Intent    radio.Intent
	Set       djSetProgress
	Ready     bool
	Show      *radioProgram `json:",omitempty"`
}

func (m model) finishRadioInterlude() model {
	if m.RadioInterlude.StationID != "" {
		m.RadioInterlude.Ready = true
		m = m.storeRadioInterlude(m.RadioInterlude)
		if m.PlaybackStatus == "" {
			m.PlaybackStatus = "Queue finished. Resume radio from Home."
		}
	}
	return m
}

func (m model) resumeRadioInterlude() model {
	interlude := m.RadioInterlude
	if !interlude.Ready {
		return m
	}
	m = m.leaveCommandMode()
	showStatus := ""
	if station, ok := radio.Find(interlude.StationID); ok {
		showStatus = interludeShowStatus(*station, interlude.Show, time.Now())
	}
	if interlude.Set.valid() {
		next := m.resumeDJSetProgress(time.Now(), interlude.Set)
		if !next.DJSet.active() {
			next.RadioInterlude = interlude
		} else if next.PendingStationID == interlude.StationID && showStatus != "" {
			next.PlaybackStatus = appendPlaybackStatus(next.PlaybackStatus, showStatus)
		}
		return next
	}
	if interlude.Intent.Active() {
		next := m.startIntent(interlude.Intent, interlude.StationID)
		if next.PendingStationID == interlude.StationID && showStatus != "" {
			next.PlaybackStatus = appendPlaybackStatus(next.PlaybackStatus, showStatus)
		}
		return next
	}
	station, ok := radio.Find(interlude.StationID)
	if !ok {
		m.PlaybackStatus = "The previous station is unavailable."
		m = m.clearRadioInterlude()
		return m
	}
	next, started := m.loadStation(*station)
	if started && showStatus != "" {
		next.PlaybackStatus = appendPlaybackStatus(next.PlaybackStatus, showStatus)
	}
	return next
}

func (m model) clearRadioInterlude() model {
	if m.RadioInterlude.StationID == "" {
		return m
	}
	return m.storeRadioInterlude(radioInterlude{})
}

type savedRadioInterlude struct {
	Interlude radioInterlude
	Revision  string
}

func readRadioInterlude(queuePath string) (savedRadioInterlude, error) {
	if queuePath == "" {
		return savedRadioInterlude{}, nil
	}
	state, err := readOptionalJSON[savedRadioInterlude](queuePath + ".interlude.json")
	if err != nil {
		return savedRadioInterlude{}, err
	}
	if state.Revision == "" || state.Interlude.StationID == "" {
		return savedRadioInterlude{}, nil
	}
	return state, nil
}

func (m model) storeRadioInterlude(next radioInterlude) model {
	m.RadioInterlude = next
	if m.MediaQueuePath == "" {
		return m
	}
	path := m.MediaQueuePath + ".interlude.json"
	err := withStateLock(path, func() error {
		current, err := readRadioInterlude(m.MediaQueuePath)
		if err != nil {
			return err
		}
		if current.Revision != m.RadioInterludeRevision {
			return errStateChanged
		}
		if next.StationID == "" {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			m.RadioInterludeRevision = ""
			return nil
		}
		revision := rand.Text()
		if err := saveStateJSON(path, savedRadioInterlude{Interlude: next, Revision: revision}); err != nil {
			return err
		}
		m.RadioInterludeRevision = revision
		return nil
	})
	if err != nil {
		m.PlaybackStatus = appendPlaybackStatus(m.PlaybackStatus, fmt.Sprintf("Save radio return: %v", err))
	}
	return m
}
