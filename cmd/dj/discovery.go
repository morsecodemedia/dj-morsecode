package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/applemusic"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type discoveryRow struct {
	Label, Group  string
	AppleMusicURL string
	Station       string
	Media         source.MediaItem
	Copies        []discoveryRow
	History       *history.Entry
	Bookmark      *observation.SavedTrack
	Note          *recapNote
}

type appleMusicOpenedMsg struct {
	Request uint64
	Err     error
}

type discoveryView struct {
	Open, Editing, Recap    bool
	Scope                   string
	Query, Status           string
	ExecutedQuery           string
	SourcesOpen, CopiesOpen bool
	CopyIndex               int
	SourceIndex             int
	Sources                 []discoverySourceState
	Context                 context.Context
	Index, Pending          int
	Request                 uint64
	Rows                    []discoveryRow
	Detail                  []string
	Cancel                  context.CancelFunc
}

func (m model) discoveryScopes() []string {
	return append([]string{"All sources", "Local only", "Radio", "History"}, m.discoveryProviderNames()...)
}

func (m model) discoveryProviderNames() []string {
	var scopes []string
	if m.hasLocalMusic() {
		scopes = append(scopes, "Local music")
	}
	if len(m.PodcastSubscriptions) > 0 {
		scopes = append(scopes, "Podcasts")
	}
	if m.hasRemoteLibrary(source.KindNavidrome) {
		scopes = append(scopes, "Navidrome")
	}
	if m.hasRemoteLibrary(source.KindJellyfin) {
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
	view.Cancel = nil
	view.Request++
	view.Editing, view.Index, view.Rows, view.Status = false, 0, nil, ""
	view.ExecutedQuery, view.Sources, view.Pending = query, nil, 0
	if view.includes("Radio") {
		for _, station := range radio.Stations {
			if !m.HiddenStations.Contains(station.ID) && matchesDiscovery(query, station.Name, station.Genre, strings.Join(station.Tags, " ")) {
				view.Rows = append(view.Rows, discoveryRow{Label: station.Name, Group: "Radio", Station: station.ID})
				if len(view.Rows) == 12 {
					break
				}
			}
		}
		view.Sources = append(view.Sources, discoverySourceState{Name: "Radio", Count: len(view.Rows)})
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
		view.Sources = append(view.Sources, discoverySourceState{Name: "History", Count: hits})
	}
	var cmds []tea.Cmd
	var localIndex map[string]cachedLocalTrack
	if m.hasLocalMusic() && view.includes("Local music") {
		localIndex = loadLocalIndex(localIndexPath())
	}
	for _, name := range m.discoveryProviderNames() {
		if !view.includes(name) {
			continue
		}
		state := discoverySourceState{Name: name}
		if name == "Local music" {
			cached := m.cachedMusic(localIndex)
			slices.SortFunc(cached, func(a, b source.MediaItem) int { return strings.Compare(a.Ref.ID, b.Ref.ID) })
			results := discoveryMedia(cached, query, "Local")
			state.Count = len(results)
			view.Rows = append(view.Rows, results...)
		}
		if name == "Podcasts" {
			cached, missing := m.discoveryPodcastItems()
			results := discoveryMedia(cached, query, "Podcast")
			state.Count = len(results)
			view.Rows = append(view.Rows, results...)
			if len(missing) == 0 {
				view.Sources = append(view.Sources, state)
				continue
			}
		}
		view.Sources = append(view.Sources, state)
		if cmd := m.startDiscoverySource(len(view.Sources) - 1); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return m, tea.Batch(cmds...)
}

func (m model) updateDiscoveryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.Discovery
	key := msg.String()
	if v.CopiesOpen {
		return m.updateDiscoveryCopies(key), nil
	}
	if key == "esc" {
		if v.SourcesOpen {
			v.SourcesOpen = false
			return m, nil
		}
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
	if v.SourcesOpen {
		switch key {
		case "up", "k":
			v.SourceIndex = max(0, v.SourceIndex-1)
		case "down", "j":
			v.SourceIndex = min(v.SourceIndex+1, len(v.Sources)-1)
		case "enter", "r":
			if v.Sources[v.SourceIndex].Failed {
				cmd := m.startDiscoverySource(v.SourceIndex)
				return m, cmd
			}
		}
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
			v.Sources = nil
			return m, nil
		}
		v.Query = editLine(v.Query, msg)
		return m, nil
	}
	switch key {
	case "r":
		if len(v.Sources) > 0 {
			v.SourcesOpen, v.SourceIndex = true, 0
		}
	case "/":
		if !v.Recap {
			v.Editing = true
		}
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Rows)-1))
	case "enter", "a", "d", "l", "o", "N":
		if v.Index >= len(v.Rows) {
			return m, nil
		}
		row := v.Rows[v.Index]
		if key == "o" {
			if len(row.Copies) > 0 {
				v.CopiesOpen, v.CopyIndex, v.Status = true, 0, ""
			}
			return m, nil
		}
		if key == "N" {
			if row.Media.Valid() && m.NamedQueues.Mode != "edit" {
				m = m.queueMediaGroup([]source.MediaItem{row.Media}, true)
				m.Discovery.Status = m.PlaybackStatus
			}
			return m, nil
		}
		if m.NamedQueues.Mode == "edit" && key == "enter" {
			if row.Media.Valid() {
				m.NamedQueues.Draft = append(m.NamedQueues.Draft, row.Media)
				m.NamedQueues.Offset = len(m.NamedQueues.Draft) - 1
				return m.closeQueueItemSearch(), nil
			}
			v.Status = "Choose a playable media result."
			return m, nil
		}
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
			if m.NamedQueues.Mode == "edit" {
				m.NamedQueues.Draft = append(m.NamedQueues.Draft, row.Media)
				m.NamedQueues.Offset = len(m.NamedQueues.Draft) - 1
				m = m.closeQueueItemSearch()
				return m, nil
			}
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
	title, footer := "SEARCH SOURCES", "/ search • enter play or open • a queue • N next • o copies • d details • esc back"
	if v.Recap {
		title, footer = "DISCOVERY RECAP", "enter open • a queue • l related • d details • esc back"
	}
	if v.CopiesOpen {
		return m.renderDiscoveryCopies()
	}
	if v.SourcesOpen {
		return m.renderDiscoverySources()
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
			if len(row.Copies) > 0 {
				label += fmt.Sprintf(" · %d copies", len(row.Copies)+1)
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
	if len(v.Sources) > 0 && !v.Editing {
		footer += " • r sources"
	}
	if v.Pending > 0 {
		rows = append(rows, fmt.Sprintf("Waiting for %d sources…", v.Pending))
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
