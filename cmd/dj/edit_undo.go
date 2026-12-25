package main

import (
	"reflect"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const undoWindow = 30 * time.Second

type queueRemovalUndo struct {
	Before, After []source.MediaItem
	Until         time.Time
}

type savedTrackUndo struct {
	Track observation.SavedTrack
	Until time.Time
}

func (m model) undoQueueRemoval() model {
	undo := m.QueueUndo
	m.QueueUndo = queueRemovalUndo{}
	switch {
	case !time.Now().Before(undo.Until):
		m.PlaybackStatus = "No recent queue removal to undo."
	case !slices.Equal(undo.After, m.MediaQueue):
		m.PlaybackStatus = "The queue has changed since the removal."
	case m.replaceMediaQueue(undo.Before):
		m.PlaybackStatus = "Queue removal undone."
	}
	return m
}

func (m model) undoSavedTrack() model {
	undo := m.TrackUndo
	m.TrackUndo = savedTrackUndo{}
	if !time.Now().Before(undo.Until) || m.ObservationHistory == nil {
		m.PlaybackStatus = "No recent bookmark removal to undo."
		return m
	}
	if m.ObservationHistory.IsTrackSaved(undo.Track.Artist, undo.Track.Title) {
		m.PlaybackStatus = "This track already has a bookmark."
		return m
	}
	if err := m.ObservationHistory.SaveTrack(undo.Track); err != nil {
		m.PlaybackStatus = err.Error()
	} else {
		m.PlaybackStatus = "Saved Track restored."
	}
	return m
}

func (m model) undoListeningProfile() model {
	view := &m.ListeningProfiles
	if view.Undo == nil || !time.Now().Before(view.UndoUntil) {
		view.Status = "No recent profile creation to undo."
		return m
	}
	path, err := listeningProfilesPath()
	if err == nil {
		err = withStateLock(path, func() error {
			items, err := readOptionalJSON[[]listeningProfile](path)
			if err != nil {
				return err
			}
			index := slices.IndexFunc(items, func(item listeningProfile) bool {
				return reflect.DeepEqual(item, *view.Undo)
			})
			if index < 0 {
				return errStateChanged
			}
			items = slices.Delete(items, index, index+1)
			if err := saveStateJSON(path, items); err != nil {
				return err
			}
			view.Items = items
			view.Index = min(view.Index, max(0, len(items)-1))
			return nil
		})
	}
	if err != nil {
		view.Status = err.Error()
	} else {
		view.Status, view.Undo = "Profile creation undone.", nil
	}
	return m
}
