package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/applemusic"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type discoveryRow struct {
	Label, Group  string
	AppleMusicURL string
	Station       string
	Media         source.MediaItem
	History       *history.Entry
	Bookmark      *observation.SavedTrack
	Note          *recapNote
}

type appleMusicOpenedMsg struct {
	Request uint64
	Err     error
}

type discoveryView struct {
	Open, Editing, Recap bool
	Scope                string
	Query, Status        string
	Index, Pending       int
	Request              uint64
	Rows                 []discoveryRow
	Detail               []string
	Cancel               context.CancelFunc
}

func (m model) discoveryScopes() []string {
	scopes := []string{"All sources", "Local only", "Radio", "History"}
	if m.MusicDirectory != "" {
		scopes = append(scopes, "Local music")
	}
	if len(m.PodcastSubscriptions) > 0 {
		scopes = append(scopes, "Podcasts")
	}
	if m.Navidrome != nil {
		scopes = append(scopes, "Navidrome")
	}
	if m.Jellyfin != nil {
		scopes = append(scopes, "Jellyfin")
	}
	if m.AppleMusic != nil {
		scopes = append(scopes, "Apple Music")
	}
	return scopes
}

func (v discoveryView) includes(group string) bool {
	return v.Scope == "" || v.Scope == "All sources" || v.Scope == group ||
		v.Scope == "Local only" && (group == "Radio" || group == "History" || group == "Local music")
}

type discoveryResultsMsg struct {
	Request uint64
	Rows    []discoveryRow
	Source  string
	Err     error
}

func matchesDiscovery(query string, fields ...string) bool {
	haystack := strings.ToLower(strings.Join(fields, " "))
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

func (m model) openDiscovery() model {
	m = m.leaveCommandMode()
	m.Discovery = discoveryView{Open: true, Editing: true, Request: m.Discovery.Request + 1}
	return m
}

func discoveryMedia(items []source.MediaItem, query, group string) []discoveryRow {
	var rows []discoveryRow
	for _, item := range items {
		if matchesDiscovery(query, item.Title, item.Artist, item.Album, item.Ref.Name) {
			label := item.Ref.Name
			if item.Title != "" {
				label = item.Title
			}
			if item.Artist != "" {
				label = item.Artist + " — " + label
			}
			rows = append(rows, discoveryRow{Label: label, Group: group, Media: item})
			if len(rows) == 12 {
				break
			}
		}
	}
	return rows
}

func (m model) searchDiscovery() (tea.Model, tea.Cmd) {
	view := &m.Discovery
	query := strings.TrimSpace(view.Query)
	if query == "" {
		return m, nil
	}
	if view.Cancel != nil {
		view.Cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	view.Cancel = cancel
	view.Request++
	request := view.Request
	view.Editing, view.Index, view.Rows, view.Status = false, 0, nil, ""
	if view.includes("Radio") {
		for _, station := range radio.Stations {
			if !m.HiddenStations.Contains(station.ID) && matchesDiscovery(query, station.Name, station.Genre, strings.Join(station.Tags, " ")) {
				view.Rows = append(view.Rows, discoveryRow{Label: station.Name, Group: "Radio", Station: station.ID})
				if len(view.Rows) == 12 {
					break
				}
			}
		}
	}
	if view.includes("History") {
		entries := m.listeningEntries()
		hits := 0
		for i := len(entries) - 1; i >= 0 && hits < 12; i-- {
			entry := entries[i]
			label := ui.ListeningEntryLabel(entry)
			if matchesDiscovery(query, label, entry.Artist, entry.Title) {
				view.Rows = append(view.Rows, discoveryRow{Group: "History", Label: label, History: &entry, Media: entry.Media})
				hits++
			}
		}
	}
	var cmds []tea.Cmd
	if directory := m.MusicDirectory; directory != "" && view.includes("Local music") {
		cmds = append(cmds, func() tea.Msg {
			cached := loadLocalIndex(localIndexPath())
			items, err := (library.MediaCatalog{Directory: directory}).Items(ctx)
			if err == nil {
				// Search paths immediately even if the user has never built a tag index.
				for i, item := range items {
					if value, ok := cached[item.Ref.URI]; ok {
						items[i] = value.Item
					}
				}
			}
			return discoveryResultsMsg{Request: request, Rows: discoveryMedia(items, query, "Local"), Source: "Local music", Err: err}
		})
	}
	if client := m.Navidrome; client != nil && view.includes("Navidrome") {
		cmds = append(cmds, func() tea.Msg {
			items, err := client.Search(ctx, query)
			return discoveryResultsMsg{Request: request, Rows: discoveryMedia(items, query, "Navidrome"), Source: "Navidrome", Err: err}
		})
	}
	if client := m.Jellyfin; client != nil && view.includes("Jellyfin") {
		cmds = append(cmds, func() tea.Msg {
			items, err := client.Search(ctx, query)
			return discoveryResultsMsg{Request: request, Rows: discoveryMedia(items, query, "Jellyfin"), Source: "Jellyfin", Err: err}
		})
	}
	if client := m.AppleMusic; client != nil && view.includes("Apple Music") {
		cmds = append(cmds, func() tea.Msg {
			items, err := client.Search(ctx, query)
			var rows []discoveryRow
			for _, item := range items {
				label := item.Name
				if item.Artist != "" {
					label = item.Artist + " — " + label
				}
				rows = append(rows, discoveryRow{
					Label: label + " (" + item.Kind + ")", Group: "Apple Music", AppleMusicURL: item.URL,
				})
			}
			return discoveryResultsMsg{Request: request, Rows: rows, Source: "Apple Music", Err: err}
		})
	}
	if len(m.PodcastSubscriptions) > 0 && view.includes("Podcasts") {
		feeds := slices.Clone(m.PodcastSubscriptions)
		cache := m.EpisodeCache
		var cached []source.MediaItem
		var missing []podcastSubscription
		for _, sub := range feeds {
			if feed, ok := cache[sub.URL]; ok {
				cached = append(cached, feed.Episodes...)
			} else {
				missing = append(missing, sub)
			}
		}
		view.Rows = append(view.Rows, discoveryMedia(cached, query, "Podcast")...)
		if len(missing) > 0 {
			cmds = append(cmds, func() tea.Msg {
				var items []source.MediaItem
				var failure error
				for _, sub := range missing {
					if ctx.Err() != nil {
						failure = ctx.Err()
						break
					}
					feed, err := podcast.ReadFeed(ctx, sub.URL)
					if err != nil {
						failure = err
						continue
					}
					items = append(items, feed.Episodes...)
				}
				return discoveryResultsMsg{Request: request, Rows: discoveryMedia(items, query, "Podcast"), Source: "Podcasts", Err: failure}
			})
		}
	}
	view.Pending = len(cmds)
	if view.Pending == 0 {
		cancel()
		view.Cancel = nil
	}
	return m, tea.Batch(cmds...)
}

func (m model) updateDiscoveryResults(msg discoveryResultsMsg) model {
	v := &m.Discovery
	if !v.Open || v.Request != msg.Request {
		return m
	}
	v.Rows = append(v.Rows, msg.Rows...)
	v.Pending = max(0, v.Pending-1)
	if msg.Err != nil {
		message := msg.Source + " search unavailable"
		if msg.Source == "Apple Music" {
			message = msg.Err.Error()
		}
		v.Status = appendPlaybackStatus(v.Status, message)
	}
	if v.Pending == 0 && v.Cancel != nil {
		v.Cancel()
		v.Cancel = nil
	}
	return m
}

func (m model) updateDiscoveryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.Discovery
	key := msg.String()
	if key == "esc" {
		if len(v.Detail) > 0 {
			v.Detail = nil
			return m, nil
		}
		if v.Editing && len(v.Rows) > 0 {
			v.Editing = false
			return m, nil
		}
		if v.Cancel != nil {
			v.Cancel()
		}
		v.Open = false
		return m, nil
	}
	if len(v.Detail) > 0 {
		return m, nil
	}
	if v.Editing {
		if key == "enter" {
			return m.searchDiscovery()
		}
		if key == "tab" {
			scopes := m.discoveryScopes()
			i := slices.Index(scopes, v.Scope)
			v.Scope = scopes[(max(0, i)+1)%len(scopes)]
			if v.Cancel != nil {
				v.Cancel()
				v.Cancel = nil
			}
			v.Request++
			v.Rows, v.Pending, v.Index, v.Status = nil, 0, 0, ""
			return m, nil
		}
		v.Query = editLine(v.Query, msg)
		return m, nil
	}
	switch key {
	case "/":
		if !v.Recap {
			v.Editing = true
		}
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Rows)-1))
	case "enter", "a", "d", "l":
		if v.Index >= len(v.Rows) {
			return m, nil
		}
		row := v.Rows[v.Index]
		if row.AppleMusicURL != "" {
			switch key {
			case "enter":
				address, ok := applemusic.Link(row.AppleMusicURL, "")
				if ok {
					request := v.Request
					return m, func() tea.Msg { return appleMusicOpenedMsg{Request: request, Err: openInBrowser(address)} }
				}
			case "d":
				v.Detail = []string{row.Label, row.Group, row.AppleMusicURL}
			}
			return m, nil
		}
		if row.Note != nil {
			if key == "enter" || key == "d" {
				v.Detail = []string{row.Note.Title, row.Note.Note.Text, row.Note.Note.Source, row.Note.Note.URL}
			}
			if key == "l" {
				return m.openRelatedTracks(row.Note.Artist, row.Note.Title)
			}
			return m, nil
		}
		if row.Bookmark != nil && !row.Media.Valid() && (key == "enter" || key == "l") {
			return m.openRelatedTracks(row.Bookmark.Artist, row.Bookmark.Title)
		}
		if row.History != nil && (key == "d" || !row.Media.Valid() && key == "enter") {
			m.HistoryDetail = row.History
			v.Open = false
			if v.Cancel != nil {
				v.Cancel()
			}
			return m, nil
		}
		if key == "d" {
			v.Detail = []string{row.Label, row.Group}
			if station, ok := radio.Find(row.Station); ok {
				v.Detail = append(v.Detail, station.Genre, strings.Join(station.Tags, ", "))
			} else if row.Media.Valid() {
				v.Detail = append(v.Detail, row.Media.Album)
			}
			return m, nil
		}
		if key == "a" && row.Media.Valid() {
			m = m.enqueueMedia(row.Media)
			m.Discovery.Status = m.PlaybackStatus
		}
		if key == "enter" {
			next, started := m, false
			if row.Media.Valid() {
				next, started = m.loadSourceMedia(row.Media)
			} else if station, ok := radio.Find(row.Station); ok {
				next, started = m.loadStation(*station)
				if started {
					next.ActiveIntent = radio.Intent{}
				}
			}
			if started {
				if next.Discovery.Cancel != nil {
					next.Discovery.Cancel()
				}
				next.Discovery.Open = false
			} else {
				next.Discovery.Status = next.PlaybackStatus
			}
			return next, nil
		}
	}
	return m, nil
}

func (m model) renderDiscovery() string {
	v := m.Discovery
	title, footer := "SEARCH SOURCES", "/ search • enter play or open • a queue • d details • esc back"
	if v.Recap {
		title, footer = "DISCOVERY RECAP", "enter open • a queue • l related • d details • esc back"
	}
	if v.Detail != nil {
		return ui.RenderInfoList(title, v.Detail, m.Width, "esc results")
	}
	var rows []string
	if v.Editing {
		scope := v.Scope
		if scope == "" {
			scope = "All sources"
		}
		rows = append(rows, scope, "Search  "+v.Query+"▏")
		footer = "tab source • enter search • ctrl+u clear • esc back"
	} else {
		count := max(1, m.infoListRows()-2)
		start := min(max(0, v.Index-count/2), max(0, len(v.Rows)-count))
		for i, row := range v.Rows[start:min(len(v.Rows), start+count)] {
			label := row.Group + "  " + row.Label
			if m.Width > 0 && m.Width < 48 {
				label = row.Label + " · " + row.Group
			}
			if i+start == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
		if len(v.Rows) == 0 && v.Pending == 0 {
			rows = append(rows, "No results yet.")
		}
		if v.Index < len(v.Rows) && v.Rows[v.Index].AppleMusicURL != "" {
			footer = "/ search • enter open in browser • d details • esc back"
		}
	}
	if v.Pending > 0 {
		rows = append(rows, fmt.Sprintf("Waiting for %d sources…", v.Pending))
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
