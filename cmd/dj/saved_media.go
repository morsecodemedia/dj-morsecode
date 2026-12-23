package main

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func (m model) findSavedMedia(track observation.SavedTrack) (tea.Model, tea.Cmd) {
	if m.MusicDirectory == "" && m.Navidrome == nil && m.Jellyfin == nil {
		m.PlaybackStatus = "Configure local music, Navidrome, or Jellyfin to find playable copies."
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if m.LibraryPicker.CancelScan != nil {
		m.LibraryPicker.CancelScan()
	}
	request := m.LibraryPicker.Request + 1
	m.LibraryPicker = libraryPicker{Open: true, Matches: true, MatchedTrack: track, Request: request, CancelScan: cancel, Status: "Finding playable copies…"}
	dir, remote, jellyfin := m.MusicDirectory, m.Navidrome, m.Jellyfin
	return m, func() tea.Msg {
		var found []source.MediaItem
		if dir != "" {
			if items, err := (library.MediaCatalog{Directory: dir}).Items(ctx); err == nil {
				indexLocalTracks(ctx, items, loadLocalIndex(localIndexPath()))
				found = append(found, items...)
			}
		}
		var lookupErr error
		if remote != nil {
			remoteCtx, stop := context.WithTimeout(ctx, 8*time.Second)
			items, err := remote.Search(remoteCtx, track.Artist+" "+track.Title)
			stop()
			lookupErr = err
			found = append(found, items...)
		}
		if jellyfin != nil {
			remoteCtx, stop := context.WithTimeout(ctx, 8*time.Second)
			items, err := jellyfin.Search(remoteCtx, track.Title)
			stop()
			if err != nil {
				lookupErr = err
			}
			found = append(found, items...)
		}
		var matches []source.MediaItem
		for _, item := range found {
			if strings.EqualFold(strings.Join(strings.Fields(item.Title), " "), strings.Join(strings.Fields(track.Title), " ")) &&
				strings.EqualFold(strings.Join(strings.Fields(item.Artist), " "), strings.Join(strings.Fields(track.Artist), " ")) {
				matches = append(matches, item)
			}
		}
		if len(matches) > 0 {
			lookupErr = nil
		}
		return libraryItemsMsg{Request: request, Items: matches, Err: lookupErr}
	}
}

func (m model) attachSavedMedia(item source.MediaItem) model {
	return m.setSavedCopy(item, false)
}

func (m model) setSavedCopy(item source.MediaItem, primary bool) model {
	p := &m.LibraryPicker
	if !p.Matches || m.ObservationHistory == nil {
		return m
	}
	track, ok := m.ObservationHistory.SavedTrack(p.MatchedTrack.Artist, p.MatchedTrack.Title)
	if !ok {
		p.Status = "The original bookmark is unavailable."
		return m
	}
	if _, err := m.mediaPlaybackAddress(item); err != nil {
		p.Status = safeDiagnostic(err.Error())
		return m
	}
	switch {
	case primary && item != track.Media:
		track.Alternates = slices.DeleteFunc(track.Alternates, func(candidate source.MediaItem) bool { return progressKey(candidate) == progressKey(item) })
		if track.Media.Valid() {
			track.Alternates = append([]source.MediaItem{track.Media}, track.Alternates...)
		}
		track.Media = item
	case !track.Media.Valid():
		track.Media = item
	default:
		if progressKey(item) != progressKey(track.Media) && !slices.ContainsFunc(track.Alternates, func(candidate source.MediaItem) bool { return progressKey(candidate) == progressKey(item) }) {
			track.Alternates = append(track.Alternates, item)
		}
	}
	if err := m.ObservationHistory.SaveTrack(track); err != nil {
		p.Status = err.Error()
		return m
	}
	m.PlaybackStatus = "Attached playable copy from " + string(item.Ref.Source.Kind) + "."
	m.LibraryPicker.Open, m.LibraryPicker.Matches = false, false
	return m
}

func (m model) openSavedCopies(track observation.SavedTrack) model {
	var items []source.MediaItem
	if track.Media.Valid() {
		items = append(items, track.Media)
	}
	items = append(items, track.Alternates...)
	if len(items) == 0 {
		m.PlaybackStatus = "Find a playable copy first."
		return m
	}
	m.LibraryPicker = libraryPicker{Open: true, Matches: true, MatchedTrack: track, Items: items, Status: "First item is the primary copy."}
	return m
}

func (m model) removeSavedAlternate(item source.MediaItem) model {
	p := &m.LibraryPicker
	if !p.Matches || m.ObservationHistory == nil {
		return m
	}
	track, ok := m.ObservationHistory.SavedTrack(p.MatchedTrack.Artist, p.MatchedTrack.Title)
	if !ok {
		return m
	}
	prior := len(track.Alternates)
	track.Alternates = slices.DeleteFunc(track.Alternates, func(candidate source.MediaItem) bool { return progressKey(candidate) == progressKey(item) })
	if prior == len(track.Alternates) {
		p.Status = "Choose a saved alternate to remove."
		return m
	}
	if err := m.ObservationHistory.SaveTrack(track); err != nil {
		p.Status = err.Error()
		return m
	}
	return m.openSavedCopies(track)
}
