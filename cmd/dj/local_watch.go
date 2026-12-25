package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type libraryChangeResult struct {
	Items                          []source.MediaItem
	Added, Removed, Moved, Changed int
}

type libraryChangeScan struct {
	Last    time.Time
	Running bool
	Notice  string
}

func (m model) watchLocalLibrary(now time.Time) (model, tea.Cmd) {
	v := &m.LibraryChangeScan
	if !m.hasLocalMusic() || v.Running || m.LibraryPicker.CancelScan != nil || now.Sub(v.Last) < time.Minute {
		return m, nil
	}
	v.Last, v.Running = now, true
	path := localIndexPath()
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		cached := loadLocalIndex(path)
		items, err := m.discoverLocalItems(ctx)
		if err != nil {
			return libraryChangeResult{}
		}
		added, removed := make(map[string]int), make(map[string]int)
		seen := make(map[string]bool)
		result := libraryChangeResult{}
		for _, item := range items {
			info, err := os.Stat(item.Ref.URI)
			if err != nil {
				continue
			}
			seen[item.Ref.URI] = true
			if prior, ok := cached[item.Ref.URI]; ok {
				if prior.Version != localIndexVersion || info.ModTime().UnixNano() != prior.Modified || info.Size() != prior.Size {
					result.Changed++
				}
			} else {
				result.Added++
				added[fmt.Sprintf("%s\x00%d\x00%d", strings.ToLower(filepath.Base(item.Ref.URI)), info.Size(), info.ModTime().UnixNano())]++
			}
		}
		for path, item := range cached {
			if !seen[path] {
				result.Removed++
				removed[fmt.Sprintf("%s\x00%d\x00%d", strings.ToLower(filepath.Base(path)), item.Size, item.Modified)]++
			}
		}
		for key, count := range added {
			result.Moved += min(count, removed[key])
		}
		result.Added -= result.Moved
		result.Removed -= result.Moved
		if result.Added+result.Removed+result.Moved+result.Changed > 0 {
			indexLocalTracks(ctx, items, cached)
			if ctx.Err() == nil {
				result.Items = append([]source.MediaItem{}, items...)
			}
		}
		return result
	}
}

func (m model) receiveLibraryChanges(result libraryChangeResult) model {
	m.LibraryChangeScan.Running = false
	if result.Items == nil {
		return m
	}
	m.LibraryChangeScan.Notice = fmt.Sprintf("Library · %d added · %d moved · %d removed · %d changed", result.Added, result.Moved, result.Removed, result.Changed)
	if m.LibraryPicker.Remote == "" && !m.LibraryPicker.Matches && m.LibraryPicker.CancelScan == nil && m.LibraryPicker.Scanned {
		rows := m.LibraryPicker.matches()
		var selected source.MediaItem
		if m.LibraryPicker.Index < len(rows) {
			selected = rows[m.LibraryPicker.Index]
		}
		m.LibraryPicker.Items = result.Items
		rows = m.LibraryPicker.matches()
		i := slices.IndexFunc(rows, func(item source.MediaItem) bool { return item.Ref == selected.Ref })
		m.LibraryPicker.Index = max(0, i)
		m.LibraryPicker.Status = m.LibraryChangeScan.Notice
	}
	return m
}
