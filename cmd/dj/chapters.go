package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type chapterView struct {
	Open     bool
	Index    int
	Request  uint64
	Root     int64
	Chapters []podcast.Chapter
	Status   string
	Cancel   context.CancelFunc
}

type chaptersMsg struct {
	Request  uint64
	Root     int64
	Chapters []podcast.Chapter
	Err      error
}

func (m model) openChapters() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	if m.Chapters.Cancel != nil {
		m.Chapters.Cancel()
	}
	request, root := m.Chapters.Request+1, m.PlayingEntryID
	m.Chapters = chapterView{Open: true, Request: request, Root: root}
	if m.SourceMedia.Kind == source.MediaAudiobook && m.Player != nil {
		chapters, _ := m.Player.Chapters()
		for _, chapter := range chapters {
			if !(chapter.Time >= 0 && chapter.Time < 1e8) {
				continue
			}
			title := chapter.Title
			if title == "" {
				title = fmt.Sprintf("Chapter %d", len(m.Chapters.Chapters)+1)
			}
			m.Chapters.Chapters = append(m.Chapters.Chapters, podcast.Chapter{Title: title, Start: time.Duration(chapter.Time * float64(time.Second))})
		}
		if len(m.Chapters.Chapters) == 0 {
			if path, err := m.localPlaybackPath(m.SourceMedia); err == nil {
				m.Chapters.Chapters, _ = readLocalAudiobookChapters(path)
			}
		}
		if len(m.Chapters.Chapters) == 0 {
			m.Chapters.Status = "No audiobook chapters found."
		}
		m.Chapters.Index = max(0, m.activeChapter())
		return m, nil
	}
	if offline := readOfflineEpisodeMetadata(m.SourceMedia); len(offline.Chapters) > 0 {
		m.Chapters.Chapters = offline.Chapters
		m.Chapters.Index = max(0, m.activeChapter())
		m.Chapters.Status = "Downloaded publisher chapters."
		return m, nil
	}
	address, origin := m.SourceMedia.ChaptersURL, m.SourceMedia.Ref.Source.URI
	if address == "" {
		m.Chapters.Status = "No publisher chapter list is available for this item."
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	m.Chapters.Cancel = cancel
	m.Chapters.Status = "Loading publisher chapters…"
	return m, func() tea.Msg {
		chapters, err := podcast.ReadChapters(ctx, address, origin)
		return chaptersMsg{Request: request, Root: root, Chapters: chapters, Err: err}
	}
}

func readLocalAudiobookChapters(mediaPath string) ([]podcast.Chapter, error) {
	if mediaPath == "" || !filepath.IsAbs(mediaPath) {
		return nil, fmt.Errorf("audiobook path is not local")
	}
	sidecar := mediaPath + ".chapters.json"
	info, err := os.Lstat(sidecar)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 1<<20 {
		return nil, fmt.Errorf("invalid chapter sidecar")
	}
	data, err := os.ReadFile(sidecar)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Chapters []struct {
			StartTime float64 `json:"startTime"`
			Title     string  `json:"title"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Chapters) == 0 || len(doc.Chapters) > 10000 {
		return nil, fmt.Errorf("invalid chapter count")
	}
	out := make([]podcast.Chapter, 0, len(doc.Chapters))
	for _, c := range doc.Chapters {
		if !(c.StartTime >= 0 && c.StartTime < 1e8) || strings.TrimSpace(c.Title) == "" {
			return nil, fmt.Errorf("invalid chapter")
		}
		out = append(out, podcast.Chapter{Title: strings.TrimSpace(c.Title), Start: time.Duration(c.StartTime * float64(time.Second))})
	}
	if !slices.IsSortedFunc(out, func(a, b podcast.Chapter) int {
		if a.Start < b.Start {
			return -1
		}
		if a.Start > b.Start {
			return 1
		}
		return 0
	}) {
		return nil, fmt.Errorf("chapters are not sorted")
	}
	return out, nil
}

func (m model) updateChapters(msg chaptersMsg) model {
	view := &m.Chapters
	if !view.Open || view.Request != msg.Request || m.PlayingEntryID != msg.Root {
		return m
	}
	if view.Cancel != nil {
		view.Cancel()
		view.Cancel = nil
	}
	view.Chapters, view.Status = msg.Chapters, ""
	view.Index = max(0, m.activeChapter())
	if msg.Err != nil {
		view.Status = msg.Err.Error()
	}
	return m
}

func (m model) activeChapter() int {
	return sort.Search(len(m.Chapters.Chapters), func(i int) bool { return m.Chapters.Chapters[i].Start > m.LastPlayback.Position }) - 1
}

func (m model) seekToMediaPosition(position time.Duration) error {
	if !m.SourceMedia.Valid() || m.Player == nil || m.PlayingEntryID == 0 || m.LastPlayback.RootID != m.PlayingEntryID {
		return fmt.Errorf("wait for this item to start playing")
	}
	return m.Player.Seek(position, true)
}

func (m model) updateChapterKey(key string) model {
	view := &m.Chapters
	switch key {
	case "esc":
		if view.Cancel != nil {
			view.Cancel()
			view.Cancel = nil
		}
		view.Open = false
	case "up", "k":
		view.Index = max(0, view.Index-1)
	case "down", "j":
		view.Index = min(view.Index+1, max(0, len(view.Chapters)-1))
	case "enter":
		if view.Index < len(view.Chapters) {
			if err := m.seekToMediaPosition(view.Chapters[view.Index].Start); err != nil {
				view.Status = err.Error()
			} else {
				view.Status = ""
			}
		}
	}
	return m
}

func (m model) renderChapters() string {
	view := m.Chapters
	count := max(1, m.infoListRows()-1)
	start := min(max(0, view.Index-count/2), max(0, len(view.Chapters)-count))
	var rows []string
	active := m.activeChapter()
	for i, chapter := range view.Chapters[start:min(len(view.Chapters), start+count)] {
		label := chapter.Start.Truncate(time.Second).String() + "  " + chapter.Title
		if i+start == active {
			label += " • playing"
		}
		if i+start == view.Index {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	if view.Status != "" {
		rows = append(rows, view.Status)
	}
	return ui.RenderInfoList("CHAPTERS", rows, m.Width, "enter jump • ↑/↓ select • esc back")
}
