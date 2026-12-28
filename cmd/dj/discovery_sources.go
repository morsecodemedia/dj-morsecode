package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type discoverySourceState struct {
	Name            string
	Count           int
	Loading, Failed bool
}

func (m model) discoveryPodcastItems() (cached []source.MediaItem, missing []podcastSubscription) {
	for _, sub := range m.PodcastSubscriptions {
		if feed, ok := m.EpisodeCache[sub.URL]; ok {
			cached = append(cached, feed.Episodes...)
		} else {
			missing = append(missing, sub)
		}
	}
	return cached, missing
}

func (m *model) startDiscoverySource(index int) tea.Cmd {
	view := &m.Discovery
	state := &view.Sources[index]
	query, request, name := view.ExecutedQuery, view.Request, state.Name
	search := m.discoverySourceSearch(name, query)
	if search == nil {
		return nil
	}
	if view.Cancel == nil {
		view.Context, view.Cancel = context.WithCancel(context.Background())
	}
	ctx := view.Context
	view.Pending++
	state.Loading, state.Failed = true, false
	return func() tea.Msg {
		timeout, cancel := context.WithTimeout(ctx, 18*time.Second)
		defer cancel()
		rows, err := search(timeout)
		return discoveryResultsMsg{Request: request, Rows: rows, Source: name, Err: err}
	}
}

type discoverySourceSearch func(context.Context) ([]discoveryRow, error)

func (m model) discoverySourceSearch(name, query string) discoverySourceSearch {
	switch name {
	case "Local music":
		return func(ctx context.Context) ([]discoveryRow, error) {
			cached := loadLocalIndex(localIndexPath())
			items, err := m.discoverLocalItems(ctx)
			if err == nil {
				indexLocalTracks(ctx, items, cached)
				err = ctx.Err()
			}
			return discoveryMedia(items, query, "Local"), err
		}
	case "Navidrome":
		client := m.remoteSearch(source.KindNavidrome)
		return func(ctx context.Context) ([]discoveryRow, error) {
			items, err := client.Search(ctx, query)
			return discoveryMedia(items, query, name), err
		}
	case "Jellyfin":
		client := m.remoteSearch(source.KindJellyfin)
		return func(ctx context.Context) ([]discoveryRow, error) {
			items, err := client.Search(ctx, query)
			return discoveryMedia(items, query, name), err
		}
	case "Apple Music":
		client := m.AppleMusic
		return func(ctx context.Context) ([]discoveryRow, error) {
			items, err := client.Search(ctx, query)
			var rows []discoveryRow
			for _, item := range items {
				label := item.Name
				if item.Artist != "" {
					label = item.Artist + " — " + label
				}
				rows = append(rows, discoveryRow{
					Label: label + " (" + item.Kind + ")", Group: name, AppleMusicURL: item.URL,
				})
			}
			return rows, err
		}
	case "Podcasts":
		_, missing := m.discoveryPodcastItems()
		return func(ctx context.Context) ([]discoveryRow, error) {
			var items []source.MediaItem
			var failure error
			for _, sub := range missing {
				if ctx.Err() != nil {
					failure = ctx.Err()
					break
				}
				feed, err := refreshSubscribedPodcast(ctx, sub, podcast.Feed{})
				if err != nil {
					failure = err
					continue
				}
				items = append(items, feed.Episodes...)
			}
			return discoveryMedia(items, query, "Podcast"), failure
		}
	default:
		return nil
	}
}

func (m model) updateDiscoveryResults(msg discoveryResultsMsg) model {
	view := &m.Discovery
	if !view.Open || view.Request != msg.Request {
		return m
	}
	index := slices.IndexFunc(view.Sources, func(state discoverySourceState) bool {
		return state.Name == msg.Source && state.Loading
	})
	if index < 0 {
		return m
	}
	state := &view.Sources[index]
	state.Loading, state.Failed = false, msg.Err != nil
	var selected discoveryRow
	if len(view.Rows) > 0 {
		selected = view.Rows[min(view.Index, len(view.Rows)-1)]
	}
	var expanded []discoveryRow
	for _, row := range view.Rows {
		copies := row.Copies
		row.Copies = nil
		expanded = append(expanded, row)
		expanded = append(expanded, copies...)
	}
	if len(expanded) != len(view.Rows) {
		view.CopiesOpen = false
		view.Rows = expanded
	}

	if msg.Source == "Local music" && msg.Err == nil {
		rows := make([]discoveryRow, 0, len(view.Rows)+len(msg.Rows))
		replaced := false
		for _, row := range view.Rows {
			if row.Group != "Local" {
				rows = append(rows, row)
				continue
			}
			if !replaced {
				rows = append(rows, msg.Rows...)
				replaced = true
			}
		}
		if !replaced {
			rows = append(rows, msg.Rows...)
		}
		view.Rows, state.Count = rows, len(msg.Rows)
		msg.Rows = nil
		if selected.Media.Valid() {
			index := slices.IndexFunc(rows, func(row discoveryRow) bool {
				return row.Group == selected.Group && row.Media.Valid() && progressKey(row.Media) == progressKey(selected.Media)
			})
			if index >= 0 {
				view.Index = index
			}
		} else if selected.Label != "" {
			index := slices.IndexFunc(rows, func(row discoveryRow) bool { return row.Group == selected.Group && row.Label == selected.Label })
			if index >= 0 {
				view.Index = index
			}
		}
		view.Index = min(view.Index, max(0, len(rows)-1))
	}
	for _, row := range msg.Rows {
		exists := slices.ContainsFunc(view.Rows, func(current discoveryRow) bool {
			if current.Group != row.Group {
				return false
			}
			if row.Media.Valid() {
				return current.Media.Valid() && progressKey(current.Media) == progressKey(row.Media)
			}
			return row.AppleMusicURL != "" && row.AppleMusicURL == current.AppleMusicURL
		})
		if !exists {
			view.Rows = append(view.Rows, row)
			state.Count++
		}
	}
	view.Pending = max(0, view.Pending-1)
	if view.Pending == 0 && view.Cancel != nil {
		view.Cancel()
		view.Context, view.Cancel = nil, nil
		denied, err := reviewedRecordingCopyPairs()
		if err != nil {
			view.Status = safeDiagnostic(err.Error())
		}
		combined, removed := discoveryRowsWithReviewedCopies(view.Rows, denied)
		if removed > 0 {
			view.Rows = combined
			if index := slices.IndexFunc(combined, func(row discoveryRow) bool {
				if row.Group == selected.Group && row.Label == selected.Label {
					return true
				}
				return slices.ContainsFunc(row.Copies, func(copy discoveryRow) bool { return copy.Group == selected.Group && copy.Label == selected.Label })
			}); index >= 0 {
				view.Index = index
			} else {
				view.Index = min(view.Index, len(combined)-1)
			}
		}
	}
	return m
}

func (m model) renderDiscoverySources() string {
	const footer = "enter retry failed source • ↑/↓ select • esc results"
	view := m.Discovery
	count := m.visibleListRows(footer, 0)
	start := min(max(0, view.SourceIndex-count/2), max(0, len(view.Sources)-count))
	var rows []string
	for i, state := range view.Sources[start:min(len(view.Sources), start+count)] {
		status := fmt.Sprintf("%d results", state.Count)
		switch {
		case state.Loading:
			status = "loading…"
		case state.Failed && state.Count > 0:
			status = fmt.Sprintf("%d results · partial failure", state.Count)
		case state.Failed:
			status = "failed"
		case state.Count == 0:
			status = "no matches"
		}
		label := state.Name + " · " + status
		if i+start == view.SourceIndex {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	return ui.RenderWrappedControls("SEARCH SOURCE STATUS", rows, m.Width, footer)
}
