package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type audiobookParts struct {
	Title, Key, Checkpoint string
	Items                  []source.MediaItem
	Index                  int
}

type audiobookPartProgress struct {
	Checkpoint string               `json:"checkpoint"`
	Completed  map[string]time.Time `json:"completed,omitempty"`
}

// readAudiobookPartProgress accepts the legacy map[string]string format.
func readAudiobookPartProgress(file string) (map[string]audiobookPartProgress, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]audiobookPartProgress{}, nil
	}
	if err != nil {
		return nil, err
	}
	var modern map[string]audiobookPartProgress
	if json.Unmarshal(data, &modern) == nil && modern != nil {
		return modern, nil
	}
	var legacy map[string]string
	if err := json.Unmarshal(data, &legacy); err != nil {
		return nil, err
	}
	out := make(map[string]audiobookPartProgress, len(legacy))
	for key, checkpoint := range legacy {
		out[key] = audiobookPartProgress{Checkpoint: checkpoint}
	}
	return out, nil
}

type audiobookPartsView struct {
	Open   bool
	Book   audiobookParts
	Resume int
	Status string
}

func bookProgressPath() (string, error) {
	root, err := recapFilePath()
	return filepath.Join(filepath.Dir(root), "audiobook-parts.json"), err
}

func localBookGroup(items []source.MediaItem, item source.MediaItem) audiobookParts {
	folder := path.Dir(item.Ref.ID)
	book := audiobookParts{Title: path.Base(folder)}
	if book.Title == "." {
		book.Title = "Audiobook folder"
	}
	ref := item
	ref.Ref.ID = folder
	book.Key = progressKey(ref)
	for _, other := range items {
		if other.Kind == source.MediaAudiobook && other.Ref.Source == item.Ref.Source && path.Dir(other.Ref.ID) == folder {
			book.Items = append(book.Items, other)
		}
	}
	order, _ := library.AudiobookPartOrder(filepath.Dir(item.Ref.URI))
	if order[filepath.Base(item.Ref.URI)] > 0 {
		book.Items = slices.DeleteFunc(book.Items, func(part source.MediaItem) bool { return order[filepath.Base(part.Ref.URI)] == 0 })
		slices.SortFunc(book.Items, func(a, b source.MediaItem) int {
			return cmp.Compare(order[filepath.Base(a.Ref.URI)], order[filepath.Base(b.Ref.URI)])
		})
		return book
	}
	if len(order) > 0 {
		book.Items = []source.MediaItem{item}
		return book
	}
	tagged := !slices.ContainsFunc(book.Items, func(item source.MediaItem) bool { return item.TrackNumber <= 0 })
	slices.SortStableFunc(book.Items, func(a, b source.MediaItem) int {
		if tagged {
			if n := cmp.Compare(a.DiscNumber, b.DiscNumber); n != 0 {
				return n
			}
			if n := cmp.Compare(a.TrackNumber, b.TrackNumber); n != 0 {
				return n
			}
		}
		return cmp.Compare(a.Ref.ID, b.Ref.ID)
	})
	return book
}

func (m model) openAudiobookParts(item source.MediaItem) model {
	if item.Kind != source.MediaAudiobook {
		return m
	}
	book := localBookGroup(m.LibraryPicker.Items, item)
	if len(book.Items) < 2 {
		m.LibraryPicker.Status = "No other audiobook parts in this folder."
		return m
	}
	v := audiobookPartsView{Open: true, Book: book}
	if path, err := bookProgressPath(); err == nil {
		markers, _ := readAudiobookPartProgress(path)
		v.Book.Checkpoint = markers[book.Key].Checkpoint
		if i := slices.IndexFunc(book.Items, func(item source.MediaItem) bool { return item.Ref.ID == v.Book.Checkpoint }); i >= 0 {
			v.Resume = i
		}
	}
	v.Book.Index = v.Resume
	m.AudiobookParts = v
	return m
}

const completedBookCheckpoint = "\x00completed"

func (m model) persistBookPart(book audiobookParts) model {
	path, err := bookProgressPath()
	if err != nil {
		return m
	}
	next := completedBookCheckpoint
	if book.Index < len(book.Items) {
		next = book.Items[book.Index].Ref.ID
	}
	err = withStateLock(path, func() error {
		markers, err := readAudiobookPartProgress(path)
		if err != nil {
			return err
		}
		if markers == nil {
			markers = make(map[string]audiobookPartProgress)
		}
		if markers[book.Key].Checkpoint != book.Checkpoint {
			return errStateChanged
		}
		progress := markers[book.Key]
		progress.Checkpoint = next
		markers[book.Key] = progress
		return saveStateJSON(path, markers)
	})
	if err != nil {
		m.PlaybackStatus = "Could not save audiobook part: " + safeDiagnostic(err.Error())
	} else if m.PlayingBook.Key == book.Key {
		m.PlayingBook.Checkpoint = next
	}
	return m
}

func (m model) loadBookPart(book audiobookParts, resume bool) (model, bool) {
	item := book.Items[book.Index]
	var next model
	var started bool
	if resume && m.mediaPosition(item) > 0 {
		next, started = m.resumeMedia(item)
	} else {
		next, started = m.loadSourceMedia(item)
	}
	if started {
		next.PlayingBook = book
		next.PlaybackStatus = fmt.Sprintf("%s · part %d of %d", book.Title, book.Index+1, len(book.Items))
		next = next.persistBookPart(book)
	}
	return next, started
}

func (m model) completeBookPart(book audiobookParts) model {
	if book.Index < 0 || book.Index >= len(book.Items) {
		return m
	}
	path, err := bookProgressPath()
	if err == nil {
		err = withStateLock(path, func() error {
			markers, err := readAudiobookPartProgress(path)
			if err != nil {
				return err
			}
			progress := markers[book.Key]
			if progress.Completed == nil {
				progress.Completed = make(map[string]time.Time)
			}
			progress.Completed[book.Items[book.Index].Ref.ID] = time.Now().UTC()
			markers[book.Key] = progress
			return saveStateJSON(path, markers)
		})
	}
	if err != nil {
		m.PlaybackStatus = "Could not save audiobook completion: " + safeDiagnostic(err.Error())
	}
	return m
}

func (m model) updateAudiobookParts(key string) model {
	v := &m.AudiobookParts
	switch key {
	case "esc":
		v.Open = false
	case "up", "k":
		v.Book.Index = max(0, v.Book.Index-1)
	case "down", "j":
		v.Book.Index = min(len(v.Book.Items)-1, v.Book.Index+1)
	case "enter", "p":
		book := v.Book
		if key == "p" {
			book.Index = v.Resume
		}
		next, started := m.loadBookPart(book, key == "p")
		if started {
			next.AudiobookParts.Open, next.LibraryPicker.Open = false, false
		} else {
			next.AudiobookParts.Status = next.PlaybackStatus
		}
		return next
	}
	return m
}

func (m model) renderAudiobookParts() string {
	v := m.AudiobookParts
	const footer = "p resume book • enter play part • ↑/↓ select • esc back"
	rows := []string{fmt.Sprintf("%s · %d parts", v.Book.Title, len(v.Book.Items))}
	rows = append(rows, mediaRows(v.Book.Items, v.Book.Index, m.visibleListRows(footer, 2), true)...)
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("AUDIOBOOK PARTS", rows, m.Width, footer)
}
