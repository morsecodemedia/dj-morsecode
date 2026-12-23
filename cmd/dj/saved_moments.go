package main

import (
	"cmp"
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

type savedMomentsView struct {
	Open, Searching      bool
	Query, Draft, Status string
	Index                int
	Items                []mediaBookmark
	Editing              string
	Target               mediaBookmark
}

func (m model) openSavedMoments() model {
	m = m.leaveCommandMode()
	m.SavedMoments = savedMomentsView{Open: true}
	return m.refreshSavedMoments()
}

func (m model) refreshSavedMoments() model {
	root, err := mediaBookmarksRoot()
	if err != nil {
		m.SavedMoments.Status = err.Error()
		return m
	}
	m.SavedMoments.Items, err = readSavedMoments(root, m.legacyMomentItems())
	m.SavedMoments.Index = min(m.SavedMoments.Index, max(0, len(m.SavedMoments.filtered())-1))
	if err != nil {
		m.SavedMoments.Status = err.Error()
	}
	return m
}

func (m model) legacyMomentItems() map[string]source.MediaItem {
	legacy := make(map[string]source.MediaItem)
	for _, entry := range m.listeningEntries() {
		if entry.Media.Valid() && isSpokenWord(entry.Media) {
			legacy[mediaBookmarkItemKey(entry.Media)] = entry.Media
		}
	}
	for _, feed := range m.EpisodeCache {
		for _, item := range feed.Episodes {
			if item.Valid() {
				key := mediaBookmarkItemKey(item)
				if !legacy[key].Valid() {
					legacy[key] = item
				}
			}
		}
	}
	return legacy
}
func readSavedMoments(root string, legacy map[string]source.MediaItem) ([]mediaBookmark, error) {
	dirs, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []mediaBookmark
	var readErr error
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		moments, err := readMediaBookmarks(filepath.Join(root, dir.Name()))
		if err != nil {
			readErr = errors.Join(readErr, err)
			continue
		}
		for _, moment := range moments {
			if !moment.Item.Valid() {
				moment.Item = legacy[dir.Name()]
			}
			if moment.Item.Valid() && isSpokenWord(moment.Item) && mediaBookmarkItemKey(moment.Item) == dir.Name() {
				items = append(items, moment)
			}
		}
	}
	slices.SortFunc(items, func(a, b mediaBookmark) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Item.Ref.Name, b.Item.Ref.Name),
			cmp.Compare(a.Position, b.Position), cmp.Compare(a.File, b.File))
	})
	return items, readErr
}

func (s savedMomentsView) filtered() []mediaBookmark {
	if s.Query == "" {
		return s.Items
	}
	var result []mediaBookmark
	for _, moment := range s.Items {
		if matchesDiscovery(s.Query, moment.Name, moment.Item.Title, moment.Item.Artist, moment.Item.Ref.Name) {
			result = append(result, moment)
		}
	}
	return result
}

func (m model) updateSavedMoments(key tea.KeyMsg) model {
	v := &m.SavedMoments
	if v.Editing != "" {
		return m.editSavedMoment(key)
	}
	if v.Searching {
		switch key.String() {
		case "esc":
			v.Searching = false
		case "enter":
			v.Searching, v.Query, v.Index = false, strings.TrimSpace(v.Draft), 0
		default:
			v.Draft = editLine(v.Draft, key)
		}
		return m
	}
	items := v.filtered()
	switch key.String() {
	case "esc":
		v.Open = false
	case "e", "d":
		if len(items) > 0 {
			v.Target = items[v.Index]
			v.Draft = v.Target.Name
			v.Editing = "rename"
			if key.String() == "d" {
				v.Editing = "delete"
			}
		}
	case "/":
		v.Searching, v.Draft = true, v.Query
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(items)-1))
	case "enter":
		if len(items) == 0 {
			return m
		}
		moment := items[v.Index]
		m.MediaBookmarks.Status = ""
		next := m.playMediaBookmark(moment.Item, moment.Position)
		if next.MediaBookmarks.Status != "" {
			next.SavedMoments.Status = next.MediaBookmarks.Status
		} else {
			next.SavedMoments.Open = false
		}
		return next
	}
	return m
}

func (m model) renderSavedMoments() string {
	v := m.SavedMoments
	footer := "/ search • e edit • d delete • enter jump • ↑/↓ select • esc back"
	var rows []string
	if v.Editing != "" {
		return m.renderEditSavedMoment()
	}
	if v.Searching {
		rows = append(rows, "Search  "+v.Draft+"▏")
		footer = "enter search • esc cancel"
	} else {
		items := v.filtered()
		if v.Query != "" {
			rows = append(rows, "Search  "+v.Query)
		}
		if len(items) == 0 {
			rows = append(rows, "No matching moments.")
		}
		reserved := len(rows)
		if v.Status != "" {
			reserved++
		}
		count := m.visibleListRows(footer, reserved)
		start := min(max(0, v.Index-count/2), max(0, len(items)-count))
		for i, moment := range items[start:min(len(items), start+count)] {
			item := moment.Item.Title
			if item == "" {
				item = moment.Item.Ref.Name
			}
			label := moment.Name + " · " + item + " · " + moment.Position.Truncate(time.Second).String()
			if i+start == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("SAVED MOMENTS LIBRARY", rows, m.Width, footer)
}

func (m model) editSavedMoment(key tea.KeyMsg) model {
	v := &m.SavedMoments
	if key.String() == "esc" {
		v.Editing = ""
		return m
	}
	if v.Editing == "rename" {
		if key.String() != "enter" {
			v.Draft = editLine(v.Draft, key)
			return m
		}
		name := cleanStationName(v.Draft)
		if !validQueueName(name) {
			v.Status = "Enter a name between 1 and 100 characters."
			return m
		}
		v.Draft, v.Editing = name, "time"
		return m
	}
	if v.Editing == "time" && key.String() != "enter" {
		switch key.String() {
		case "left":
			v.Target.Position = max(0, v.Target.Position-time.Second)
		case "right":
			v.Target.Position += time.Second
		case "down":
			v.Target.Position = max(0, v.Target.Position-15*time.Second)
		case "up":
			v.Target.Position += 15 * time.Second
		}
		return m
	}
	if v.Editing == "delete" && key.String() != "y" {
		return m
	}
	dir, err := mediaBookmarksDir(v.Target.Item)
	if err == nil {
		path := filepath.Join(dir, v.Target.File)
		if _, err = os.Stat(path); err == nil {
			if v.Editing == "delete" {
				err = os.Remove(path)
			} else {
				v.Target.Name = v.Draft
				err = saveStateJSON(path, v.Target)
			}
		}
	}
	if err != nil {
		v.Status = err.Error()
		return m
	}
	v.Status = "Moment updated."
	if v.Editing == "delete" {
		v.Status = "Moment removed."
	}
	v.Editing = ""
	return m.refreshSavedMoments()
}

func (m model) renderEditSavedMoment() string {
	v := m.SavedMoments
	rows := []string{v.Target.Item.Title}
	footer := "enter timestamp • esc cancel"
	switch v.Editing {
	case "rename":
		rows = append(rows, v.Draft+"▏")
	case "time":
		rows = append(rows, v.Draft+" · "+v.Target.Position.String())
		footer = "←/→ 1s • ↑/↓ 15s • enter save • esc cancel"
	case "delete":
		rows = append(rows, fmt.Sprintf("Delete %s at %s?", v.Target.Name, v.Target.Position))
		footer = "y delete • esc cancel"
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("EDIT SAVED MOMENT", rows, m.Width, footer)
}
