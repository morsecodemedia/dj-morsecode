package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

const musicLinkBatchLimit = 256 << 10

type musicLinkBatchRow struct {
	Link     musicLink
	Label    string
	Selected bool
}

type musicLinkBatch struct {
	Open, File, Reviewing bool
	Input, Status         string
	Index                 int
	Rows                  []musicLinkBatchRow
}

func reviewMusicLinkBatch(input string, existing []musicLink) []musicLinkBatchRow {
	seen := make(map[string]bool)
	for _, link := range existing {
		seen[link.filename()] = true
	}
	var rows []musicLinkBatchRow
	for i, line := range strings.Split(input, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		link, err := parseMusicLink(line)
		label := fmt.Sprintf("Line %d · ", i+1)
		switch {
		case err != nil:
			rows = append(rows, musicLinkBatchRow{Label: label + "Unsupported link"})
		case seen[link.filename()]:
			rows = append(rows, musicLinkBatchRow{Label: label + "Duplicate · " + link.display()})
		default:
			rows = append(rows, musicLinkBatchRow{Label: label + link.display(), Link: link, Selected: true})
			seen[link.filename()] = true
		}
	}
	return rows
}

func readMusicLinkBatchFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("choose a regular text file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, musicLinkBatchLimit)
	return string(data), err
}

func (m model) updateMusicLinkBatch(key tea.KeyMsg) model {
	v := &m.MusicLinks
	b := &v.Batch
	if key.String() == "esc" {
		if b.Reviewing {
			b.Reviewing, b.Status = false, ""
		} else {
			*b = musicLinkBatch{}
		}
		return m
	}
	if !b.Reviewing {
		switch key.Type {
		case tea.KeyTab:
			b.File, b.Input, b.Status = !b.File, "", ""
		case tea.KeyEnter:
			content := b.Input
			if b.File {
				value, err := readMusicLinkBatchFile(strings.TrimSpace(content))
				if err != nil {
					b.Status = err.Error()
					return m
				}
				content = value
			}
			existing, err := readMusicLinks(v.Dir)
			if err != nil {
				b.Status = err.Error()
				return m
			}
			b.Rows, b.Index, b.Status = reviewMusicLinkBatch(strings.TrimPrefix(content, "\ufeff"), existing), 0, ""
			if len(b.Rows) == 0 {
				b.Status = "Enter or paste at least one link."
				return m
			}
			b.Reviewing = true
		case tea.KeyCtrlJ:
			if !b.File && len(b.Input) < musicLinkBatchLimit {
				b.Input += "\n"
			}
		case tea.KeyRunes, tea.KeySpace:
			input := string(key.Runes)
			if b.File {
				b.Input = editLine(b.Input, key)
			} else if len(b.Input)+len(input) <= musicLinkBatchLimit {
				b.Input += input
			} else {
				b.Status = "Pasted batch exceeds the size limit."
			}
		default:
			b.Input = editLine(b.Input, key)
		}
		return m
	}
	switch key.String() {
	case "up", "k":
		b.Index = max(0, b.Index-1)
	case "down", "j":
		b.Index = min(b.Index+1, len(b.Rows)-1)
	case " ":
		if row := &b.Rows[b.Index]; row.Link.URL != "" {
			row.Selected = !row.Selected
		}
	case "s":
		added := 0
		for i := range b.Rows {
			row := &b.Rows[i]
			if !row.Selected {
				continue
			}
			err := writeStateJSON(filepath.Join(v.Dir, row.Link.filename()), row.Link, false)
			if err != nil && !os.IsExist(err) {
				b.Status = fmt.Sprintf("Saved %d before error: %v", added, err)
				v.refresh()
				return m
			}
			row.Selected = false
			if err == nil {
				added++
			}
		}
		*b = musicLinkBatch{}
		v.Status = fmt.Sprintf("Imported %d links.", added)
		v.refresh()
	}
	return m
}

func (m model) renderMusicLinkBatch() string {
	b := m.MusicLinks.Batch
	footer := "tab text/file • enter review • esc cancel"
	var rows []string
	switch {
	case b.Reviewing:
		footer = "space select • s save selected • ↑/↓ move • esc edit"
		count := m.visibleListRows(footer, 1)
		start := min(max(0, b.Index-count/2), max(0, len(b.Rows)-count))
		for i, row := range b.Rows[start:min(start+count, len(b.Rows))] {
			label := row.Label
			if row.Link.URL != "" {
				if row.Selected {
					label = "✓ " + label
				} else {
					label = "○ " + label
				}
			}
			if start+i == b.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	case b.File:
		rows = append(rows, "Text file path", b.Input+"▏")
	default:
		rows = append(rows, "Paste one Spotify or YouTube Music link per line.")
		if s := strings.TrimSpace(b.Input); s != "" {
			rows = append(rows, fmt.Sprintf("%d lines entered", strings.Count(s, "\n")+1))
		}
	}
	if b.Status != "" {
		rows = append(rows, b.Status)
	}
	return ui.RenderWrappedControls("IMPORT MUSIC LINKS", rows, m.Width, footer)
}
