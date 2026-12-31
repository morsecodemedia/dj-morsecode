package main

import (
	"context"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type blindRemoteMusicRequest struct {
	libraries []string
}

type blindRemoteMusicResult struct {
	request *blindRemoteMusicRequest
	items   []source.MediaItem
}

func (m model) requestBlindRemoteMusic(now time.Time) (model, tea.Cmd) {
	state := &m.PlaySchedule
	if !state.Enabled || state.Paused || state.BlindRemote != nil || !now.Before(state.Until) {
		return m, nil
	}
	var ids []string
	for i, slot := range state.Slots {
		if !state.Skipped[i] && slot.End.After(now) && slot.Blind != nil && slot.Blind.MusicPercent > 0 {
			ids = append(ids, slot.Blind.MusicLibraries...)
		}
	}
	if len(ids) == 0 {
		return m, nil
	}

	var configured []remoteCatalogPager
	if m.Navidrome != nil {
		configured = append(configured, m.Navidrome)
	}
	if m.Jellyfin != nil {
		configured = append(configured, m.Jellyfin)
	}
	for _, client := range m.ExtraRemoteLibraries.Navidrome {
		configured = append(configured, client)
	}
	for _, client := range m.ExtraRemoteLibraries.Jellyfin {
		configured = append(configured, client)
	}

	var clients []remoteCatalogPager
	request := &blindRemoteMusicRequest{}
	for _, client := range configured {
		id := client.CatalogSource().ID
		if slices.Contains(ids, id) {
			request.libraries = append(request.libraries, id)
			clients = append(clients, client)
		}
	}
	if len(clients) == 0 {
		return m, nil
	}
	state.BlindRemote, state.BlindRemoteBusy = request, true
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		pages := make([][]source.MediaItem, len(clients))
		var work sync.WaitGroup
		for i, client := range clients {
			work.Go(func() { pages[i] = readBlindRemoteMusic(ctx, client) })
		}
		work.Wait()
		return blindRemoteMusicResult{request, slices.Concat(pages...)}
	}
}

func readBlindRemoteMusic(ctx context.Context, client remoteCatalogPager) []source.MediaItem {
	const pageSize, limit = 100, 300
	catalog := client.CatalogSource()
	var tracks []source.MediaItem
	seen := make(map[string]bool)
	for offset := 0; offset < limit; offset += pageSize {
		page, size, err := client.CatalogTrackPage(ctx, offset, pageSize)
		if err != nil || size < len(page) || size > pageSize || size < 0 {
			break
		}
		for _, item := range page {
			if item.Kind == source.MediaTrack && item.Valid() && item.Ref.Source == catalog && !seen[item.Ref.ID] {
				tracks = append(tracks, item)
				seen[item.Ref.ID] = true
			}
		}
		if size < pageSize {
			break
		}
	}
	return tracks
}

func (m model) receiveBlindRemoteMusic(result blindRemoteMusicResult) model {
	state := &m.PlaySchedule
	if state.BlindRemoteBusy && state.BlindRemote == result.request {
		state.BlindMusic = append(slices.Clone(state.BlindMusic), result.items...)
		state.BlindRemoteBusy = false
	}
	return m
}
