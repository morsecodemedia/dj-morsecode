package main

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

const bookmarkRecordLimit = 32 << 10

type mediaBookmark struct {
	Name     string
	Position time.Duration
	End      time.Duration    `json:",omitempty"`
	Item     source.MediaItem `json:",omitzero"`
	File     string           `json:"-"`
}

type mediaBookmarkView struct {
	Open, Naming, ConfirmDelete bool
	Item                        source.MediaItem
	Dir, Name, Status           string
	Index                       int
	Position                    time.Duration
	End, RangeStart             time.Duration
	RangeMarked                 bool
	Items                       []mediaBookmark
}

func mediaBookmarksRoot() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dj-morsecode", "media-bookmarks"), nil
}

func mediaBookmarkItemKey(item source.MediaItem) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(progressKey(item))))
}

func mediaBookmarksDir(item source.MediaItem) (string, error) {
	root, err := mediaBookmarksRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, mediaBookmarkItemKey(item)), nil
}

func readMediaBookmarks(dir string) ([]mediaBookmark, error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var bookmarks []mediaBookmark
	for _, entry := range files {
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() > bookmarkRecordLimit {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var bookmark mediaBookmark
		if json.Unmarshal(data, &bookmark) == nil && bookmark.Position >= 0 && (bookmark.End == 0 || bookmark.End > bookmark.Position) && cleanStationName(bookmark.Name) != "" {
			bookmark.File = entry.Name()
			bookmarks = append(bookmarks, bookmark)
		}
	}
	slices.SortFunc(bookmarks, func(a, b mediaBookmark) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name), cmp.Compare(a.File, b.File))
	})
	return bookmarks, nil
}

func (m model) openMediaBookmarks(item source.MediaItem) model {
	m = m.leaveCommandMode()
	if !item.Valid() || !isSpokenWord(item) {
		return m
	}
	view := mediaBookmarkView{Open: true, Item: item}
	dir, err := mediaBookmarksDir(item)
	if err == nil {
		view.Dir = dir
		view.Items, err = readMediaBookmarks(dir)
	}
	if err != nil {
		view.Status = err.Error()
	}
	m.MediaBookmarks = view
	return m
}

func (m model) playingBookmarkItem() bool {
	return m.playingMediaBookmark(m.MediaBookmarks.Item)
}

func (m model) playingMediaBookmark(item source.MediaItem) bool {
	return m.PendingEntryID == 0 && m.PlayingEntryID != 0 && m.LastPlayback.Valid &&
		!m.LastPlayback.IsIdle && m.LastPlayback.RootID == m.PlayingEntryID &&
		isSpokenWord(m.SourceMedia) && progressKey(m.SourceMedia) == progressKey(item)
}

func (m model) updateMediaBookmarks(msg tea.KeyMsg) model {
	v := &m.MediaBookmarks
	key := msg.String()
	if v.Naming {
		switch key {
		case "esc":
			v.Naming = false
		case "enter":
			name := cleanStationName(v.Name)
			if name == "" || len([]rune(name)) > 100 {
				v.Status = "Choose a name between 1 and 100 characters."
				return m
			}
			bookmark := mediaBookmark{Name: name, Position: v.Position, End: v.End, Item: v.Item}
			if data, err := json.Marshal(bookmark); err != nil || len(data) >= bookmarkRecordLimit {
				v.Status = "This item has too much metadata to save as a moment."
				return m
			}
			filename := rand.Text() + ".json"
			err := writeStateJSON(filepath.Join(v.Dir, filename), bookmark, false)
			if err != nil {
				v.Status = err.Error()
				return m
			}
			v.Naming, v.Status = false, "Moment saved."
			v.reload(filename)
		default:
			v.Name = editLine(v.Name, msg)
		}
		return m
	}
	if v.ConfirmDelete {
		switch key {
		case "esc":
			v.ConfirmDelete = false
		case "y":
			file := v.Items[v.Index].File
			if err := os.Remove(filepath.Join(v.Dir, file)); err != nil && !os.IsNotExist(err) {
				v.Status = err.Error()
				return m
			}
			v.ConfirmDelete, v.Status = false, "Moment removed."
			v.reload("")
		}
		return m
	}
	switch key {
	case "esc", "m":
		v.Open = false
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Items)-1))
	case "a":
		if !m.playingBookmarkItem() || v.Dir == "" {
			v.Status = "Start playing this item to save a moment."
		} else {
			v.Naming, v.Name, v.Status = true, "", ""
			v.Position, v.End = max(0, m.LastPlayback.Position), 0
		}
	case "b":
		if m.playingBookmarkItem() {
			v.RangeStart = m.LastPlayback.Position
			v.RangeMarked = true
			v.Status = "Excerpt start marked. Play or seek forward and press B."
		}
	case "B":
		if v.RangeMarked && m.playingBookmarkItem() && m.LastPlayback.Position > v.RangeStart {
			v.Position, v.End = v.RangeStart, m.LastPlayback.Position
			v.Naming, v.RangeMarked, v.Name = true, false, ""
		}
	case "d":
		v.ConfirmDelete = len(v.Items) > 0
	case "enter":
		if len(v.Items) == 0 {
			return m
		}
		return m.playMediaBookmarkRange(v.Item, v.Items[v.Index])
	}
	return m
}

func (m model) playMediaBookmarkRange(item source.MediaItem, moment mediaBookmark) model {
	next := m.playMediaBookmark(item, moment.Position)
	if moment.End > moment.Position && next.MediaBookmarks.Status == "" {
		next.ExcerptRoot = next.PendingEntryID
		if next.ExcerptRoot == 0 {
			next.ExcerptRoot = next.PlayingEntryID
		}
		next.ExcerptEnd = moment.End
	}
	return next
}

func (m model) playMediaBookmark(item source.MediaItem, position time.Duration) model {
	if m.playingMediaBookmark(item) {
		if err := m.seekToMediaPosition(position); err != nil {
			m.MediaBookmarks.Status = err.Error()
		} else {
			m.PlaybackGeneration++
			m.MediaBookmarks.Open = false
		}
		return m
	}
	next, started := m.loadSourceMedia(item)
	if !started {
		m.MediaBookmarks.Status = next.PlaybackStatus
		return m
	}
	next.PendingMediaOffset = position
	next.MediaBookmarks.Open = false
	next.HistoryDetail, next.ListeningHistoryOpen = nil, false
	return next
}

func (v *mediaBookmarkView) reload(selected string) {
	items, err := readMediaBookmarks(v.Dir)
	if err != nil {
		v.Status = err.Error()
		return
	}
	v.Items = items
	v.Index = min(v.Index, max(0, len(items)-1))
	if index := slices.IndexFunc(items, func(item mediaBookmark) bool { return item.File == selected }); index >= 0 {
		v.Index = index
	}
}

func (m model) renderMediaBookmarks() string {
	v := m.MediaBookmarks
	title, footer := "SAVED MOMENTS", "↵ jump • a moment • b start • B excerpt • d remove • esc"
	itemName := v.Item.Title
	if itemName == "" {
		itemName = v.Item.Ref.Name
	}
	rows := []string{itemName}
	switch {
	case v.Naming:
		footer = "enter save • esc cancel"
		rows = append(rows, v.Position.Truncate(time.Second).String()+" · "+v.Name+"▏")
	case v.ConfirmDelete:
		footer = "y remove • esc cancel"
		rows = append(rows, "Remove "+v.Items[v.Index].Name+"?")
	case len(v.Items) == 0:
		if m.playingBookmarkItem() {
			footer = "a moment • b mark start • B save excerpt • esc"
		}
		rows = append(rows, "No saved moments.")
	default:
		if m.playingBookmarkItem() {
			footer = "a save moment • " + footer
		}
		reserved := 1
		if v.Status != "" {
			reserved++
		}
		count := m.visibleListRows(footer, reserved)
		start := min(max(0, v.Index-count/2), max(0, len(v.Items)-count))
		for i, item := range v.Items[start:min(len(v.Items), start+count)] {
			label := item.Position.Truncate(time.Second).String() + " · " + item.Name
			if i+start == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
