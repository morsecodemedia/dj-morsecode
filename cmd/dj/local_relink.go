package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type localRelinkView struct {
	Open, Review bool
	Index        int
	Original     source.MediaItem
	Candidates   []source.MediaItem
	Request      uint64
	Cancel       context.CancelFunc
	Status       string
}

type localRelinkResult struct {
	Request uint64
	Items   []source.MediaItem
	Err     error
}

func localRelinkPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "local-relinks.json"), err
}

func (m model) findLocalRelink(item source.MediaItem) (tea.Model, tea.Cmd) {
	if item.Ref.Source.Kind != source.KindLocal {
		return m, nil
	}
	if _, err := m.localPlaybackPath(item); err == nil {
		m.PlaybackStatus = "This local item is already available."
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := m.LocalRelink.Request + 1
	m.LocalRelink = localRelinkView{Open: true, Original: item, Request: request, Cancel: cancel, Status: "Finding likely replacements…"}
	return m, func() tea.Msg {
		items, err := m.discoverLocalItems(ctx)
		cached := loadLocalIndex(localIndexPath())
		stem := func(p string) string { return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)) }
		original := item
		if entry, ok := cached[item.Ref.URI]; ok && progressKey(entry.Item) == progressKey(item) {
			original = entry.Item
		}
		var matches []source.MediaItem
		for _, candidate := range items {
			if ctx.Err() != nil {
				break
			}
			if candidate.Kind != original.Kind {
				continue
			}
			sameName := strings.EqualFold(stem(original.Ref.ID), stem(candidate.Ref.ID))
			tagged := original.Artist != "" && original.Title != ""
			info, statErr := os.Stat(candidate.Ref.URI)
			if statErr != nil {
				continue
			}
			if entry, ok := cached[candidate.Ref.URI]; ok && entry.Item.Ref.Source == candidate.Ref.Source &&
				entry.Size == info.Size() && entry.Modified == info.ModTime().UnixNano() {
				candidate = entry.Item
			} else if tagged {
				library.ReadTags(ctx, &candidate)
			}
			sameTags := tagged && strings.EqualFold(original.Artist, candidate.Artist) &&
				strings.EqualFold(original.Title, candidate.Title) && (original.Album == "" || strings.EqualFold(original.Album, candidate.Album))
			if sameTags || sameName {
				matches = append(matches, candidate)
			}
		}
		return localRelinkResult{request, matches, err}
	}
}

func (m model) receiveLocalRelink(msg localRelinkResult) model {
	v := &m.LocalRelink
	if !v.Open || v.Cancel == nil || msg.Request != v.Request {
		return m
	}
	v.Cancel()
	v.Cancel = nil
	v.Candidates = msg.Items
	v.Status = "Select a replacement to review."
	if len(msg.Items) == 0 {
		v.Status = "No matching local files found."
	}
	if msg.Err != nil && len(msg.Items) == 0 {
		v.Status = safeDiagnostic(msg.Err.Error())
	}
	return m
}

func (m model) updateLocalRelink(key string) model {
	v := &m.LocalRelink
	if key == "esc" {
		if v.Review {
			v.Review = false
			return m
		}
		if v.Cancel != nil {
			v.Cancel()
			v.Cancel = nil
		}
		v.Open = false
		return m
	}
	if len(v.Candidates) == 0 {
		return m
	}
	switch key {
	case "up", "k":
		if !v.Review {
			v.Index = max(0, v.Index-1)
		}
	case "down", "j":
		if !v.Review {
			v.Index = min(len(v.Candidates)-1, v.Index+1)
		}
	case "enter":
		v.Review = true
	case "y":
		if !v.Review {
			return m
		}
		item := v.Candidates[v.Index]
		if _, err := m.configuredLocalPlaybackPath(item); err != nil {
			v.Status = safeDiagnostic(err.Error())
			return m
		}
		path, err := localRelinkPath()
		if err == nil {
			err = withStateLock(path, func() error {
				if _, err := m.localPlaybackPath(v.Original); err == nil {
					return fmt.Errorf("the original reference already resolves; reopen the queue or bookmark")
				}
				entries, err := readOptionalJSON[map[string]source.MediaItem](path)
				if err != nil {
					return err
				}
				if entries == nil {
					entries = make(map[string]source.MediaItem)
				}
				entries[progressKey(v.Original)] = item
				return saveStateJSON(path, entries)
			})
		}
		if err != nil {
			v.Status = err.Error()
			return m
		}
		m.LocalRelink.Open = false
		m.PlaybackStatus = "Local file relinked."
	}
	return m
}

func (m model) renderLocalRelink() string {
	v := m.LocalRelink
	footer := "enter preview • ↑/↓ choose • esc back"
	rows := []string{"Original  " + v.Original.Ref.ID}
	if v.Review {
		rows = append(rows, "Replacement  "+v.Candidates[v.Index].Ref.URI, "Saved references will resolve to this file.")
		footer = "y relink • esc choose another"
	} else {
		count := m.visibleListRows(footer, 2)
		start := min(max(0, v.Index-count/2), max(0, len(v.Candidates)-count))
		for i, candidate := range v.Candidates[start:min(start+count, len(v.Candidates))] {
			line := fmt.Sprintf("%s · %s", candidate.Title, candidate.Ref.URI)
			if start+i == v.Index {
				line = "▶ " + line
			}
			rows = append(rows, line)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("RELINK LOCAL FILE", rows, m.Width, footer)
}
