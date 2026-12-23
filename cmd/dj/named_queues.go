package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type namedQueue struct {
	Name  string
	Items []source.MediaItem
}

type namedQueueView struct {
	Mode, Name, Status string
	Dir                string
	Index, Offset      int
	Queues             []namedQueue
	Reviewed           []source.MediaItem
	Rows               []string
}

func (q namedQueue) filename() string {
	return fmt.Sprintf("%x.json", sha256.Sum256([]byte(strings.ToLower(q.Name))))
}

func queuePresetsDir() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "named-queues"), err
}

func readNamedQueues(dir string) ([]namedQueue, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var queues []namedQueue
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		data, err := remote.ReadLimit(file, 16<<20)
		file.Close()
		if err != nil {
			continue
		}
		var queue namedQueue
		if json.Unmarshal(data, &queue) == nil && validQueueName(queue.Name) && queue.filename() == entry.Name() && len(queue.Items) > 0 {
			queues = append(queues, queue)
		}
	}
	slices.SortFunc(queues, func(a, b namedQueue) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return queues, nil
}

func validQueueName(name string) bool {
	return name != "" && name == cleanStationName(name) && len([]rune(name)) <= 100
}

func (m model) openNamedQueues(mode string) model {
	dir, err := queuePresetsDir()
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	m.NamedQueues = namedQueueView{Mode: mode, Dir: dir}
	if mode == "browse" {
		queues, err := readNamedQueues(dir)
		if err != nil {
			m.NamedQueues.Status = err.Error()
		}
		m.NamedQueues.Queues = queues
	}
	return m
}

func (m model) reviewNamedQueue(queue namedQueue) ([]source.MediaItem, []string) {
	var items []source.MediaItem
	var rows []string
	for _, item := range queue.Items {
		label := strings.Trim(strings.Join([]string{item.Artist, item.Title}, " — "), " —")
		if label == "" {
			label = item.Ref.Name
		}
		if _, err := m.mediaPlaybackAddress(item); err != nil {
			rows = append(rows, "Unavailable · "+label+" · "+safeDiagnostic(err.Error()))
		} else {
			items = append(items, item)
			rows = append(rows, label)
		}
	}
	return items, rows
}

func (m model) updateNamedQueues(key tea.KeyMsg) model {
	v := &m.NamedQueues
	if key.String() == "esc" {
		if v.Mode == "review" {
			v.Mode, v.Status = "browse", ""
		} else {
			*v = namedQueueView{}
		}
		return m
	}
	switch v.Mode {
	case "name":
		if key.String() != "enter" {
			v.Name = editLine(v.Name, key)
			return m
		}
		queue := namedQueue{Name: cleanStationName(v.Name), Items: m.MediaQueue}
		if !validQueueName(queue.Name) {
			v.Status = "Use a name between 1 and 100 characters."
		} else if len(queue.Items) == 0 {
			v.Status = "Queue is empty."
		} else if data, err := json.Marshal(queue); err != nil || len(data) >= 16<<20 {
			v.Status = "This queue is too large to save."
		} else if err := writeStateJSON(filepath.Join(v.Dir, queue.filename()), queue, false); errors.Is(err, os.ErrExist) {
			v.Status = "A queue already has that name. Choose another name."
		} else if err != nil {
			v.Status = err.Error()
		} else {
			*v = namedQueueView{}
			m.PlaybackStatus = "Saved queue " + queue.Name + "."
		}
	case "browse":
		switch key.String() {
		case "up", "k":
			v.Index = max(0, v.Index-1)
		case "down", "j":
			v.Index = min(v.Index+1, max(0, len(v.Queues)-1))
		case "enter":
			if len(v.Queues) > 0 {
				v.Reviewed, v.Rows = m.reviewNamedQueue(v.Queues[v.Index])
				v.Mode, v.Offset, v.Status = "review", 0, ""
			}
		}
	case "review":
		switch key.String() {
		case "up", "k":
			v.Offset = max(0, v.Offset-1)
		case "down", "j":
			v.Offset = min(v.Offset+1, max(0, len(v.Rows)-1))
		case "a", "r":
			queue := v.Queues[v.Index]
			usable, rows := m.reviewNamedQueue(queue)
			if !slices.Equal(usable, v.Reviewed) {
				v.Reviewed, v.Rows = usable, rows
				v.Status = "Availability changed. Review again."
				return m
			}
			if len(usable) == 0 {
				v.Status = "No available items to load."
				return m
			}
			if key.String() == "a" {
				usable = slices.Concat(m.MediaQueue, usable)
			}
			if m.replaceMediaQueue(usable) {
				*v = namedQueueView{}
				m.MediaQueueIndex = 0
				m.PlaybackStatus = "Loaded queue " + queue.Name + "."
			} else {
				v.Status = m.PlaybackStatus
			}
		}
	}
	return m
}

func (m model) renderNamedQueues() string {
	v := m.NamedQueues
	title, footer := "NAMED QUEUES", "enter review • ↑/↓ select • esc back"
	var rows []string
	switch v.Mode {
	case "name":
		title, footer = "SAVE QUEUE", "enter save • esc cancel"
		rows = append(rows, v.Name+"▏")
	case "browse":
		if len(v.Queues) == 0 {
			rows = append(rows, "No named queues.")
		}
		count := m.visibleListRows(footer, 1)
		start := min(max(0, v.Index-count/2), max(0, len(v.Queues)-count))
		for i, queue := range v.Queues[start:min(len(v.Queues), start+count)] {
			label := fmt.Sprintf("%s · %d items", queue.Name, len(queue.Items))
			if i+start == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	case "review":
		title, footer = "REVIEW QUEUE · "+v.Queues[v.Index].Name, "a append • r replace upcoming • ↑/↓ scroll • esc back"
		count := m.visibleListRows(footer, 2)
		start := min(v.Offset, max(0, len(v.Rows)-count))
		rows = append(rows, fmt.Sprintf("%d available · %d unavailable", len(v.Reviewed), len(v.Rows)-len(v.Reviewed)))
		rows = append(rows, v.Rows[start:min(len(v.Rows), start+count)]...)
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
