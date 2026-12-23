package main

import (
	"context"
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
	p := &m.LibraryPicker
	track := p.MatchedTrack
	if !p.Matches || m.ObservationHistory == nil || !m.ObservationHistory.IsTrackSaved(track.Artist, track.Title) {
		p.Status = "The original bookmark is unavailable."
		return m
	}
	if _, err := m.mediaPlaybackAddress(item); err != nil {
		p.Status = safeDiagnostic(err.Error())
		return m
	}
	track.Media = item
	if err := m.ObservationHistory.SaveTrack(track); err != nil {
		p.Status = err.Error()
		return m
	}
	m.PlaybackStatus = "Attached playable copy from " + string(item.Ref.Source.Kind) + "."
	m.LibraryPicker.Open, m.LibraryPicker.Matches = false, false
	return m
}
