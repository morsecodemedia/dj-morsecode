package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) closeQueueItemSearch() model {
	if m.Discovery.Cancel != nil {
		m.Discovery.Cancel()
	}
	m.Discovery.Open = false
	return m
}

func (m model) updateNamedQueueContents(key string) model {
	v := &m.NamedQueues
	switch key {
	case "up", "k":
		v.Offset = max(0, v.Offset-1)
	case "down", "j":
		v.Offset = min(v.Offset+1, max(0, len(v.Draft)-1))
	case "enter":
		if v.Mode == "edit" {
			if len(v.Draft) == 0 {
				v.Status = "Add at least one item to save this queue."
			} else {
				v.Mode, v.Status = "edit-review", ""
			}
		}
	case "s":
		if v.Mode == "edit-review" {
			if err := saveNamedQueueContents(v.Dir, v.Target, namedQueue{Name: v.Target.Name, Items: v.Draft}); err != nil {
				v.Status = err.Error()
			} else {
				v.Mode, v.Status = "browse", "Saved queue updated."
				v.refresh()
			}
		}
	case "/":
		if v.Mode == "edit" {
			return m.openDiscovery()
		}
	case "d", "[", "]":
		if v.Mode != "edit" || len(v.Draft) == 0 {
			return m
		}
		i := v.Offset
		if key == "d" {
			v.Draft = slices.Delete(v.Draft, i, i+1)
			v.Offset = min(i, max(0, len(v.Draft)-1))
		} else {
			next := i + 1
			if key == "[" {
				next = i - 1
			}
			if next >= 0 && next < len(v.Draft) {
				v.Draft[i], v.Draft[next] = v.Draft[next], v.Draft[i]
				v.Offset = next
			}
		}
	}
	return m
}

func saveNamedQueueContents(dir string, before, after namedQueue) error {
	path := filepath.Join(dir, before.filename())
	return withStateLock(path, func() error {
		queues, err := readNamedQueues(dir)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(queues, func(q namedQueue) bool { return q.Name == before.Name && slices.Equal(q.Items, before.Items) }) {
			return fmt.Errorf("the saved queue changed; reopen it to review")
		}
		data, err := json.Marshal(after)
		if err != nil {
			return err
		}
		if len(data) >= 16<<20 {
			return fmt.Errorf("this queue is too large to save")
		}
		if slices.Equal(before.Items, after.Items) {
			return nil
		}
		if _, err := writeNamedQueueSnapshot(dir, before, time.Now()); err != nil {
			return err
		}
		return saveStateJSON(path, after)
	})
}

func (m model) renderNamedQueueContents() string {
	v := m.NamedQueues
	title, footer := "EDIT SAVED QUEUE", "/ find item • [/] move • d remove • enter review • esc discard"
	if v.Mode == "edit-review" {
		title, footer = "REVIEW SAVED QUEUE", "s save • ↑/↓ scroll • esc edit"
	}
	rows := []string{fmt.Sprintf("%s · %d items", v.Target.Name, len(v.Draft))}
	rows = append(rows, mediaRows(v.Draft, v.Offset, m.visibleListRows(footer, 2), true)...)
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
