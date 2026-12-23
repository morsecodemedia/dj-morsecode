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

type mediaBookmark struct {
	Name     string
	Position time.Duration
	File     string `json:"-"`
}

type mediaBookmarkView struct {
	Open, Naming, ConfirmDelete bool
	Item                        source.MediaItem
	Dir, Name, Status           string
	Index                       int
	Position                    time.Duration
	Items                       []mediaBookmark
}

func mediaBookmarksDir(item source.MediaItem) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(progressKey(item))))
	return filepath.Join(dir, "dj-morsecode", "media-bookmarks", key), nil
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
		if err != nil || info.Size() > 4096 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var bookmark mediaBookmark
		if json.Unmarshal(data, &bookmark) == nil && bookmark.Position >= 0 && cleanStationName(bookmark.Name) != "" {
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
	return m.PendingEntryID == 0 && m.PlayingEntryID != 0 && m.LastPlayback.Valid &&
		!m.LastPlayback.IsIdle && m.LastPlayback.RootID == m.PlayingEntryID &&
		isSpokenWord(m.SourceMedia) && progressKey(m.SourceMedia) == progressKey(m.MediaBookmarks.Item)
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
			filename := rand.Text() + ".json"
			err := writeStateJSON(filepath.Join(v.Dir, filename), mediaBookmark{Name: name, Position: v.Position}, false)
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
			v.Position = max(0, m.LastPlayback.Position)
		}
	case "d":
		v.ConfirmDelete = len(v.Items) > 0
	case "enter":
		if len(v.Items) == 0 {
			return m
		}
		position := v.Items[v.Index].Position
		if m.playingBookmarkItem() {
			if err := m.seekToMediaPosition(position); err != nil {
				v.Status = err.Error()
			} else {
				m.PlaybackGeneration++
				v.Open = false
			}
			return m
		}
		next, started := m.loadSourceMedia(v.Item)
		if !started {
			v.Status = next.PlaybackStatus
			return m
		}
		next.PendingMediaOffset = position
		next.MediaBookmarks.Open = false
		next.HistoryDetail, next.ListeningHistoryOpen = nil, false
		return next
	}
	return m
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
	title, footer := "SAVED MOMENTS", "enter jump • d remove • esc back"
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
			footer = "a save current moment • esc back"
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
