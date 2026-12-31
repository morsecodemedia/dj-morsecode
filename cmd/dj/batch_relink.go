package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type batchRelinkRow struct {
	Old, New source.MediaItem
	Uses     []string
	Move     *libraryMove
	Selected bool
}

type batchRelinkView struct {
	Open, Review bool
	Index        int
	Rows         []batchRelinkRow
	Request      uint64
	Cancel       context.CancelFunc
	Status       string
}

type batchRelinkResult struct {
	Request   uint64
	Rows      []batchRelinkRow
	Ambiguous int
	Err       error
}

func (m model) openBatchRelink() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	m.refreshMediaQueue()
	v := &m.BatchRelink
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	*v = batchRelinkView{Open: true, Request: v.Request + 1, Cancel: cancel, Status: "Finding unique replacements…"}
	request := v.Request
	var missing []batchRelinkRow
	add := func(item source.MediaItem, label string) {
		if item.Ref.Source.Kind != source.KindLocal || !item.Valid() {
			return
		}
		key := progressKey(item)
		i := slices.IndexFunc(missing, func(r batchRelinkRow) bool { return progressKey(r.Old) == key })
		if i < 0 {
			if _, err := m.localPlaybackPath(item); err != nil {
				missing = append(missing, batchRelinkRow{Old: item, Uses: []string{label}})
			}
		} else if !slices.Contains(missing[i].Uses, label) {
			missing[i].Uses = append(missing[i].Uses, label)
		}
	}
	for _, item := range m.MediaQueue {
		add(item, "queue")
	}
	if dir, err := queuePresetsDir(); err == nil {
		if queues, err := readNamedQueues(dir); err == nil {
			for _, queue := range queues {
				for _, item := range queue.Items {
					add(item, "named queue "+queue.Name)
				}
			}
		}
	}
	for _, track := range m.savedTracks() {
		add(track.Media, "Saved Tracks")
		for _, item := range track.Alternates {
			add(item, "Saved Tracks")
		}
	}
	for _, entry := range m.listeningEntries() {
		if m.mediaPosition(entry.Media) > 0 {
			add(entry.Media, "resume")
		}
	}
	if root, err := mediaBookmarksRoot(); err == nil {
		if moments, err := readSavedMoments(root, m.legacyMomentItems()); err == nil {
			for _, moment := range moments {
				add(moment.Item, "Saved Moments")
			}
		}
	}
	return m, func() tea.Msg {
		result := batchRelinkResult{Request: request}
		items, err := m.discoverLocalItems(ctx)
		result.Err = err
		cached := loadLocalIndex(localIndexPath())
		for i, item := range items {
			if entry, ok := cached[item.Ref.URI]; ok {
				items[i] = entry.Item
			}
		}
		for _, row := range missing {
			if ctx.Err() != nil {
				break
			}
			moveIndex := slices.IndexFunc(m.LibraryChangeScan.Moves, func(move libraryMove) bool {
				return progressKey(move.Old) == progressKey(row.Old) && move.matchesCurrent()
			})
			if moveIndex >= 0 {
				move := m.LibraryChangeScan.Moves[moveIndex]
				row.New, row.Move = move.New, &move
				result.Rows = append(result.Rows, row)
				continue
			}
			var best []source.MediaItem
			for _, item := range items {
				if item.Kind != row.Old.Kind {
					continue
				}
				tags := row.Old.Artist != "" && row.Old.Title != "" && strings.EqualFold(item.Artist, row.Old.Artist) && strings.EqualFold(item.Title, row.Old.Title) &&
					(row.Old.Album == "" || strings.EqualFold(item.Album, row.Old.Album))
				name := strings.EqualFold(filepath.Base(item.Ref.ID), filepath.Base(row.Old.Ref.ID))
				if tags || name {
					best = append(best, item)
				}
			}
			if len(best) == 1 {
				row.New = best[0]
				result.Rows = append(result.Rows, row)
			}
			if len(best) > 1 {
				result.Ambiguous++
			}
		}
		return result
	}
}

func (m model) receiveBatchRelink(msg batchRelinkResult) model {
	v := &m.BatchRelink
	if !v.Open || v.Cancel == nil || v.Request != msg.Request {
		return m
	}
	v.Cancel()
	v.Cancel = nil
	v.Rows = msg.Rows
	v.Status = fmt.Sprintf("%d proposed replacements · %d ambiguous matches", len(msg.Rows), msg.Ambiguous)
	if msg.Err != nil {
		v.Status = appendPlaybackStatus(v.Status, safeDiagnostic(msg.Err.Error()))
	}
	return m
}

func (m model) updateBatchRelink(key string) model {
	v := &m.BatchRelink
	switch key {
	case "esc":
		if v.Review {
			v.Review = false
			return m
		}
		if v.Cancel != nil {
			v.Cancel()
		}
		v.Open = false
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(max(0, len(v.Rows)-1), v.Index+1)
	case " ":
		if len(v.Rows) > 0 && !v.Review {
			v.Rows[v.Index].Selected = !v.Rows[v.Index].Selected
		}
	case "enter":
		v.Review = len(v.Rows) > 0
	case "y":
		if !v.Review {
			return m
		}
		path, err := localRelinkPath()
		if err == nil {
			err = withStateLock(path, func() error {
				entries, err := readOptionalJSON[map[string]source.MediaItem](path)
				if err != nil {
					return err
				}
				if entries == nil {
					entries = make(map[string]source.MediaItem)
				}
				for _, row := range v.Rows {
					if !row.Selected {
						continue
					}
					if row.Move != nil && !row.Move.matchesCurrent() {
						return errStateChanged
					}
					if _, err := m.configuredLocalPlaybackPath(row.New); err != nil {
						return err
					}
					if _, err := m.localPlaybackPath(row.Old); err == nil {
						return errStateChanged
					}
					entries[progressKey(row.Old)] = row.New
				}
				return saveStateJSON(path, entries)
			})
		}
		if err != nil {
			v.Status = err.Error()
		} else {
			v.Open = false
			m.PlaybackStatus = "Approved local replacements saved."
		}
	}
	return m
}

func (m model) renderBatchRelink() string {
	v := m.BatchRelink
	footer := "space mark • ↵ review • ↑↓ scroll • esc"
	if v.Review {
		footer = "y save marked • esc edit"
	}
	rows := []string{v.Status}
	count := m.visibleListRows(footer, 1)
	start := min(max(0, v.Index-count/2), max(0, len(v.Rows)-count))
	for i, r := range v.Rows[start:min(start+count, len(v.Rows))] {
		mark := "○ "
		if r.Selected {
			mark = "✓ "
		}
		if i+start == v.Index {
			mark = "▶ " + mark
		}
		detail := mark + r.Old.Ref.ID + " → " + r.New.Ref.ID + " · " + strings.Join(r.Uses, ", ")
		if r.Move != nil {
			if r.Old.Ref.Source.URI != r.New.Ref.Source.URI {
				detail += " · root " + r.Old.Ref.Source.URI + " → " + r.New.Ref.Source.URI
			}
			detail += " · matching filename, size and modification time"
		}
		rows = append(rows, detail)
	}
	return ui.RenderWrappedControls("BATCH FILE RELINK", rows, m.Width, footer)
}
