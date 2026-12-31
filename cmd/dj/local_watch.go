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
	Moves                          []libraryMove
	Added, Removed, Moved, Changed int
}

type libraryChangeScan struct {
	Last    time.Time
	Running bool
	Notice  string
	Moves   []libraryMove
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
		added, removed := make(map[string][]cachedLocalTrack), make(map[string][]cachedLocalTrack)
		seen := make(map[string]bool)
		result := libraryChangeResult{}
		for _, item := range items {
			info, err := os.Stat(item.Ref.URI)
			if err != nil {
				continue
			}
			seen[item.Ref.URI] = true
			if prior, ok := cached[item.Ref.URI]; ok {
				if prior.Version != localIndexVersion || prior.Item.Kind != item.Kind || info.ModTime().UnixNano() != prior.Modified || info.Size() != prior.Size {
					result.Changed++
				}
			} else {
				result.Added++
				key := libraryMoveKey(item.Ref.URI, info.Size(), info.ModTime().UnixNano())
				added[key] = append(added[key], cachedLocalTrack{Item: item, Size: info.Size(), Modified: info.ModTime().UnixNano()})
			}
		}
		for path, item := range cached {
			if !seen[path] {
				result.Removed++
				if _, err := os.Lstat(path); os.IsNotExist(err) {
					key := libraryMoveKey(path, item.Size, item.Modified)
					removed[key] = append(removed[key], item)
				}
			}
		}
		for key, candidates := range added {
			if len(candidates) == 1 && len(removed[key]) == 1 {
				old, next := removed[key][0], candidates[0]
				result.Moves = append(result.Moves, libraryMove{Old: old.Item, New: next.Item, Size: next.Size, Modified: next.Modified})
			}
		}
		slices.SortFunc(result.Moves, func(a, b libraryMove) int { return strings.Compare(a.Old.Ref.URI, b.Old.Ref.URI) })
		result.Moved = len(result.Moves)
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
	moves := append(slices.Clone(result.Moves), m.LibraryChangeScan.Moves...)
	m.LibraryChangeScan.Moves = moves[:min(len(moves), 200)]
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

type libraryMove struct {
	Old, New       source.MediaItem
	Size, Modified int64
}

func libraryMoveKey(path string, size, modified int64) string {
	return fmt.Sprintf("%s\x00%d\x00%d", strings.ToLower(filepath.Base(path)), size, modified)
}

func (move libraryMove) matchesCurrent() bool {
	info, err := os.Lstat(move.New.Ref.URI)
	return err == nil && info.Mode().IsRegular() && info.Size() == move.Size && info.ModTime().UnixNano() == move.Modified
}
