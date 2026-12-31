package main

import (
	"cmp"
	"context"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"path"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type libraryPicker struct {
	AlternateCheckpoint time.Duration
	MatchedTrack        observation.SavedTrack
	Open                bool
	Index               int
	Items               []source.MediaItem
	Query               string
	Searching           bool
	Status              string
	CancelScan          context.CancelFunc
	Request             uint64
	Scanned             bool
	Remote              source.Kind
	Matches             bool
	RemoteTrail         []libraryPage
	QueueAlbum          bool
	QueueAlbumNext      bool
	PageTitle           string
}

type libraryPage struct {
	Items []source.MediaItem
	Index int
	Title string
}

type libraryItemsMsg struct {
	Request uint64
	Items   []source.MediaItem
	Err     error
}

func (m model) openLocalLibrary() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	if m.LibraryPicker.Scanned && m.LibraryPicker.Remote == "" && !m.LibraryPicker.Matches {
		m.LibraryPicker.Open = true
		if m.LibraryChangeScan.Notice != "" {
			m.LibraryPicker.Status = m.LibraryChangeScan.Notice
		}
		return m, nil
	}
	return m.scanLocalLibrary(false)
}

func (m model) scanLocalLibrary(force bool) (tea.Model, tea.Cmd) {
	if m.LibraryPicker.CancelScan != nil {
		m.LibraryPicker.CancelScan()
	}
	ctx, cancel := context.WithCancel(context.Background())
	request := m.LibraryPicker.Request + 1
	if m.LibraryPicker.Remote != "" || m.LibraryPicker.Matches {
		m.LibraryPicker.Query = ""
	}
	m.LibraryPicker = libraryPicker{Open: true, CancelScan: cancel, Request: request, Query: m.LibraryPicker.Query, Status: "Scanning music folder…"}
	var cached map[string]cachedLocalTrack
	if !force {
		cached = loadLocalIndex(localIndexPath())
		m.LibraryPicker.Items = m.cachedMusic(cached)
		slices.SortFunc(m.LibraryPicker.Items, func(a, b source.MediaItem) int { return cmp.Compare(a.Ref.ID, b.Ref.ID) })
	}
	return m, func() tea.Msg {
		items, err := m.discoverLocalItems(ctx)
		if err == nil {
			indexLocalTracks(ctx, items, cached)
		}
		return libraryItemsMsg{Request: request, Items: items, Err: err}
	}
}

func (m model) updateLibraryItems(msg libraryItemsMsg) model {
	picker := &m.LibraryPicker
	if !picker.Open || picker.Request != msg.Request {
		return m
	}
	if picker.CancelScan != nil {
		picker.CancelScan()
	}
	picker.CancelScan = nil
	if picker.QueueAlbum {
		next := picker.QueueAlbumNext
		picker.QueueAlbum, picker.QueueAlbumNext = false, false
		if msg.Err == nil && len(msg.Items) > 0 {
			m = m.queueMediaGroup(msg.Items, next)
			m.LibraryPicker.Status = m.PlaybackStatus
			return m
		} else if msg.Err != nil {
			picker.Status = msg.Err.Error()
		} else {
			picker.Status = "This album has no playable tracks."
		}
		return m
	}
	picker.Items = msg.Items
	picker.Index = min(picker.Index, max(0, len(picker.matches())-1))
	picker.Scanned = msg.Err == nil
	picker.Status = ""
	if msg.Err != nil {
		picker.Status = msg.Err.Error()
	} else if len(msg.Items) == 0 {
		picker.Status = "No supported audio files found."
		if picker.Remote != "" {
			picker.Status = "No tracks found."
		}
		if picker.Matches {
			picker.Status = "No matching playable copies found."
		}
	}
	return m
}

func (p libraryPicker) matches() []source.MediaItem {
	words := strings.Fields(strings.ToLower(p.Query))
	if p.Remote != "" || p.Matches || len(words) == 0 {
		return p.Items
	}
	var result []source.MediaItem
	for _, item := range p.Items {
		candidate := strings.ToLower(strings.Join([]string{item.Ref.Name, item.Artist, item.Title, item.Album, item.AlbumArtist}, " "))
		matched := true
		for _, word := range words {
			if !strings.Contains(candidate, word) {
				matched = false
				break
			}
		}
		if matched {
			result = append(result, item)
		}
	}
	return result
}

func (m model) updateLocalLibrary(msg tea.KeyMsg) model {
	p := &m.LibraryPicker
	if p.Searching {
		switch msg.String() {
		case "enter", "esc":
			p.Searching = false
		default:
			p.Query = editLine(p.Query, msg)
			p.Index = 0
		}
		return m
	}

	items := p.matches()
	switch msg.String() {
	case "P", "D":
		if p.Matches && p.Index < len(items) {
			if msg.String() == "P" {
				return m.setSavedCopy(items[p.Index], true)
			}
			return m.removeSavedAlternate(items[p.Index])
		}
	case "s":
		if p.Matches && p.Index < len(items) {
			return m.attachSavedMedia(items[p.Index])
		}
	case "esc":
		if p.CancelScan != nil {
			p.CancelScan()
		}
		p.Open = false
		p.Matches = false
	case "/":
		if !p.Matches {
			p.Searching = true
		}
	case "up", "k":
		p.Index = max(0, p.Index-1)
	case "down", "j":
		p.Index = min(p.Index+1, max(0, len(items)-1))
	case "a", "A", "F", "enter", "p", "N", "B", "G":
		if p.Index >= len(items) {
			return m
		}
		item := items[p.Index]
		if msg.String() == "G" {
			return m.openAudiobookParts(item)
		}
		if msg.String() == "p" {
			if item.Kind != source.MediaAudiobook {
				return m
			}
			next, started := m.resumeMedia(item)
			if started {
				next.LibraryPicker.Open = false
			} else {
				next.LibraryPicker.Status = next.PlaybackStatus
			}
			return next
		}
		if (p.Remote != "" || p.Matches) && (msg.String() == "A" || msg.String() == "F") {
			return m
		}
		if msg.String() == "N" {
			m = m.queueMediaGroup([]source.MediaItem{item}, true)
			m.LibraryPicker.Status = m.PlaybackStatus
			return m
		}
		if msg.String() == "B" && p.Remote == "" && !p.Matches {
			m = m.enqueueLibraryGroup(item, true, true)
			m.LibraryPicker.Status = m.PlaybackStatus
			return m
		}
		if msg.String() == "A" || msg.String() == "F" {
			m = m.enqueueLibraryGroup(item, msg.String() == "A")
			m.LibraryPicker.Status = m.PlaybackStatus
		} else if msg.String() == "a" {
			m = m.enqueueMedia(item)
			m.LibraryPicker.Status = m.PlaybackStatus
		} else if next, started := m.loadSourceMedia(item); started {
			next.LibraryPicker.Open = false
			if p.Matches {
				next.SavedTracksOpen = false
				if p.AlternateCheckpoint > 0 && p.AlternateCheckpoint < item.Duration && compatibleMediaCheckpoint(p.MatchedTrack.Media, item) {
					next.PendingMediaOffset = p.AlternateCheckpoint
				}
			}
			next.LibraryPicker.Matches = false
			return next
		} else {
			p.Status = next.PlaybackStatus
		}
	}
	return m
}

func (m model) renderLocalLibrary() string {
	p := m.LibraryPicker
	items := p.matches()
	labels := slices.Clone(items)
	for index, item := range labels {
		switch item.Kind {
		case source.MediaArtist:
			labels[index].Ref.Name = "Artist  " + item.Ref.Name
		case source.MediaAlbum:
			labels[index].Ref.Name = "Album  " + item.Ref.Name + " • " + item.Artist
		default:
			if item.Title != "" {
				labels[index].Ref.Name = strings.Trim(strings.Join([]string{item.Artist, item.Title, item.Album}, " • "), " •")
				if p.Matches {
					labels[index].Ref.Name += " • " + string(item.Ref.Source.Kind)
				}
			}
		}
	}
	for index, item := range labels {
		if item.Ref.Source.ID != "" && (item.Ref.Source.Kind == source.KindNavidrome || item.Ref.Source.Kind == source.KindJellyfin) {
			labels[index].Ref.Name += " • " + item.Ref.Source.ID
		}
		if item.Kind == source.MediaAudiobook {
			labels[index].Ref.Name += " • audiobook"
			if position := m.mediaPosition(item); position > 0 {
				labels[index].Ref.Name += " • " + position.String()
			}
		}
	}
	rows := mediaRows(labels, p.Index, max(1, m.infoListRows()-2), false)
	if p.Status != "" {
		rows = append(rows, p.Status)
	} else if p.Query != "" && len(items) == 0 {
		rows = append(rows, "No tracks match the search.")
	}
	if p.Searching || p.Query != "" {
		rows = append([]string{"Search  " + p.Query}, rows...)
	}
	footer := "/ search • enter play • a track • A album • N next • B album next • F folder • p resume book • G book parts • r rescan • esc back"
	if p.Searching {
		footer = "enter done • ctrl+u clear • esc back to list"
	}
	if p.Matches {
		return ui.RenderWrappedControls("PLAYABLE MATCHES", rows, m.Width, "enter play • a queue • s attach • P primary • D remove alternate • esc back")
	}
	if p.Remote != "" {
		footer = "/ search • enter open/play • a queue track/album • N play next • esc back"
		if p.Searching {
			footer = "enter search • ctrl+u clear • esc back to list"
		}
		if p.PageTitle != "" {
			rows = append([]string{p.PageTitle}, rows...)
		}
		return ui.RenderInfoList(strings.ToUpper(p.remoteLabel()), rows, m.Width, footer)
	}
	return ui.RenderInfoList("LOCAL MUSIC", rows, m.Width, footer)
}

func (m model) enqueueLibraryGroup(selected source.MediaItem, album bool, playNext ...bool) model {
	if album && selected.Album == "" {
		m.PlaybackStatus = "No album tag. Press F to queue the folder."
		return m
	}
	albumArtist := func(item source.MediaItem) string {
		if item.AlbumArtist != "" {
			return item.AlbumArtist
		}
		return item.Artist
	}
	var group []source.MediaItem
	for _, item := range m.LibraryPicker.Items {
		sameFolder := item.Ref.Source == selected.Ref.Source && path.Dir(item.Ref.ID) == path.Dir(selected.Ref.ID)
		sameAlbum := strings.EqualFold(item.Album, selected.Album) &&
			strings.EqualFold(albumArtist(item), albumArtist(selected))
		if (album && sameAlbum) || (!album && sameFolder) {
			if _, err := m.mediaPlaybackAddress(item); err != nil {
				m.PlaybackStatus = err.Error()
				return m
			}
			group = append(group, item)
		}
	}
	ordered := true
	for _, item := range group {
		ordered = ordered && item.TrackNumber > 0
	}
	slices.SortFunc(group, func(a, b source.MediaItem) int {
		if ordered {
			if order := cmp.Compare(max(1, a.DiscNumber), max(1, b.DiscNumber)); order != 0 {
				return order
			}
			if order := cmp.Compare(a.TrackNumber, b.TrackNumber); order != 0 {
				return order
			}
		}
		return cmp.Compare(a.Ref.ID, b.Ref.ID)
	})
	return m.queueMediaGroup(group, len(playNext) > 0 && playNext[0])
}

type remoteMusicLibrary interface {
	Browse(context.Context, string) ([]source.MediaItem, error)
	Children(context.Context, source.MediaItem) ([]source.MediaItem, error)
}

func (p libraryPicker) remoteLabel() string {
	if p.Remote == source.KindJellyfin {
		return "Jellyfin"
	}
	return "Navidrome"
}

func (m model) remoteMusic(kind source.Kind) remoteMusicLibrary {
	client := m.remoteSearch(kind)
	if len(client.Clients) == 0 {
		return nil
	}
	return client
}

func (m model) openRemoteMusic(kind source.Kind) (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	if m.LibraryPicker.CancelScan != nil {
		m.LibraryPicker.CancelScan()
	}
	m.LibraryPicker = libraryPicker{Open: true, Remote: kind, Request: m.LibraryPicker.Request + 1}
	if m.remoteMusic(kind) == nil {
		m.LibraryPicker.Status = "Configure " + m.LibraryPicker.remoteLabel() + " to connect."
	} else {
		m.LibraryPicker.Searching = true
		m.LibraryPicker.Status = "Enter an artist, album, or track to search."
	}
	return m, nil
}

func (m model) searchRemoteMusic() (tea.Model, tea.Cmd) {
	p := &m.LibraryPicker
	client := m.remoteMusic(p.Remote)
	if client == nil || strings.TrimSpace(p.Query) == "" {
		return m, nil
	}
	if p.CancelScan != nil {
		p.CancelScan()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	p.CancelScan = cancel
	p.Request++
	request, query := p.Request, p.Query
	p.Searching = false
	p.RemoteTrail = nil
	p.QueueAlbum, p.QueueAlbumNext = false, false
	p.PageTitle = ""
	p.Items = nil
	p.Index = 0
	p.Status = "Searching " + p.remoteLabel() + "…"
	return m, func() tea.Msg {
		items, err := client.Browse(ctx, query)
		return libraryItemsMsg{Request: request, Items: items, Err: err}
	}
}

func (m model) updateRemoteMusic(key string) (tea.Model, tea.Cmd, bool) {
	p := &m.LibraryPicker
	client := m.remoteMusic(p.Remote)
	if p.Searching || client == nil {
		return m, nil, false
	}
	if key == "esc" && len(p.RemoteTrail) > 0 {
		if p.CancelScan != nil {
			p.CancelScan()
			p.CancelScan = nil
		}
		page := p.RemoteTrail[len(p.RemoteTrail)-1]
		p.RemoteTrail = p.RemoteTrail[:len(p.RemoteTrail)-1]
		p.Items, p.Index, p.PageTitle, p.Status = page.Items, page.Index, page.Title, ""
		p.Request++
		p.QueueAlbum, p.QueueAlbumNext = false, false
		return m, nil, true
	}
	if (key != "enter" && key != "a" && key != "N") || p.Index >= len(p.Items) {
		return m, nil, false
	}
	item := p.Items[p.Index]
	if item.Kind != source.MediaAlbum && item.Kind != source.MediaArtist {
		return m, nil, false
	}
	if key != "enter" && item.Kind != source.MediaAlbum {
		return m, nil, true
	}
	if p.CancelScan != nil {
		p.CancelScan()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	p.CancelScan = cancel
	p.Request++
	request := p.Request
	p.QueueAlbum, p.QueueAlbumNext = key != "enter", key == "N"
	if !p.QueueAlbum {
		p.RemoteTrail = append(slices.Clone(p.RemoteTrail), libraryPage{p.Items, p.Index, p.PageTitle})
		p.Items, p.Index, p.PageTitle = nil, 0, item.Ref.Name
	}
	p.Status = "Loading " + item.Ref.Name + "…"
	return m, func() tea.Msg {
		items, err := client.Children(ctx, item)
		return libraryItemsMsg{Request: request, Items: items, Err: err}
	}, true
}
