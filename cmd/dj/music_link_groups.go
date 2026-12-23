package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type musicLinkGroup struct {
	Name string
	URLs []string
}

type musicLinkGroupView struct {
	Mode, Input, Status string
	Index               int
	Items               []musicLinkGroup
	Draft               musicLinkGroup
}

func (m model) openMusicLinkGroups() model {
	v := &m.MusicLinks
	v.Groups = musicLinkGroupView{Mode: "list"}
	file := filepath.Join(v.Dir, "collections.json")
	data, err := os.ReadFile(file)
	if err == nil {
		if err = json.Unmarshal(data, &v.Groups.Items); err != nil {
			v.Groups.Status = err.Error()
		}
	} else if !os.IsNotExist(err) {
		v.Groups.Status = err.Error()
	}
	return m
}

func (v musicLinksView) groupLinks() []musicLink {
	var links []musicLink
	group := v.Groups.Draft
	for _, link := range v.Links {
		if slices.Contains(group.URLs, link.URL) {
			links = append(links, link)
		}
	}
	return links
}

func (m model) updateMusicLinkGroups(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.MusicLinks
	g := &v.Groups
	key := msg.String()
	if key == "esc" {
		switch g.Mode {
		case "list":
			g.Mode = ""
		case "export":
			g.Mode, g.Input = "open", ""
		default:
			g.Mode, g.Index = "list", 0
		}
		return m, nil
	}
	switch g.Mode {
	case "name", "export":
		if key != "enter" {
			g.Input = editLine(g.Input, msg)
			return m, nil
		}
		value := strings.TrimSpace(g.Input)
		if value == "" {
			return m, nil
		}
		if g.Mode == "name" {
			value = cleanStationName(value)
			if !validQueueName(value) || slices.ContainsFunc(g.Items, func(c musicLinkGroup) bool { return strings.EqualFold(c.Name, value) }) {
				g.Status = "Choose a unique collection name."
				return m, nil
			}
			g.Draft, g.Mode, g.Index = musicLinkGroup{Name: value}, "edit", 0
		} else {
			f, err := stateFile(value)
			if err == nil {
				links := v.groupLinks()
				for _, link := range links {
					if _, err = fmt.Fprintln(f, link.URL); err != nil {
						break
					}
				}
				err = finishStateExport(f, err)
			}
			if err != nil {
				g.Status = err.Error()
			} else {
				g.Mode, g.Status = "open", "Collection exported."
			}
		}
		return m, nil
	}
	links := v.groupLinks()
	size := len(g.Items)
	switch g.Mode {
	case "edit":
		size = len(v.Links)
	case "open":
		size = len(links)
	}
	switch key {
	case "up", "k":
		g.Index = max(0, g.Index-1)
	case "down", "j":
		g.Index = min(g.Index+1, max(0, size-1))
	case "a":
		if g.Mode == "list" {
			g.Mode, g.Input, g.Status = "name", "", ""
		}
	case "e", "enter":
		if g.Mode == "list" && size > 0 {
			g.Draft = g.Items[g.Index]
			g.Draft.URLs = slices.Clone(g.Draft.URLs)
			g.Index, g.Status = 0, ""
			g.Mode = "open"
			if key == "e" {
				g.Mode = "edit"
			}
		} else if g.Mode == "open" && size > 0 && key == "enter" {
			url := links[g.Index].URL
			return m, func() tea.Msg { return openMusicLinkInBrowser(url) }
		}
	case " ":
		if g.Mode == "edit" && size > 0 {
			url := v.Links[g.Index].URL
			if i := slices.Index(g.Draft.URLs, url); i >= 0 {
				g.Draft.URLs = slices.Delete(g.Draft.URLs, i, i+1)
			} else {
				g.Draft.URLs = append(g.Draft.URLs, url)
			}
		}
	case "s":
		if g.Mode == "edit" {
			if len(g.Draft.URLs) == 0 {
				g.Status = "Select at least one link."
				return m, nil
			}
			items := slices.Clone(g.Items)
			if i := slices.IndexFunc(items, func(c musicLinkGroup) bool { return c.Name == g.Draft.Name }); i >= 0 {
				items[i] = g.Draft
			} else {
				items = append(items, g.Draft)
			}
			if err := saveStateJSON(filepath.Join(v.Dir, "collections.json"), items); err != nil {
				g.Status = err.Error()
			} else {
				g.Items, g.Mode, g.Index, g.Status = items, "list", 0, "Collection saved."
			}
		}
	case "x":
		if g.Mode == "open" && size > 0 {
			g.Mode, g.Input, g.Status = "export", "", ""
		}
	}
	return m, nil
}

func (m model) renderMusicLinkGroups() string {
	v := m.MusicLinks
	g := v.Groups
	footer := "a new • e edit • enter open • ↑/↓ move • esc"
	var rows []string
	switch g.Mode {
	case "name", "export":
		footer = "enter confirm • esc cancel"
		prompt := "Collection name"
		if g.Mode == "export" {
			prompt = "New text file path"
		}
		rows = append(rows, prompt, g.Input+"▏")
	case "open", "edit":
		links := v.groupLinks()
		footer = "enter open link • x export URLs • ↑/↓ move • esc"
		if g.Mode == "edit" {
			links = v.Links
			footer = "space select • s save • ↑/↓ move • esc"
		}
		rows = append(rows, g.Draft.Name)
		for _, link := range links {
			label := link.display()
			if g.Mode == "edit" {
				if slices.Contains(g.Draft.URLs, link.URL) {
					label = "✓ " + label
				} else {
					label = "○ " + label
				}
			}
			rows = append(rows, label)
		}
		rows = append(rows[:1], visibleMusicGroupRows(rows[1:], g.Index, m.visibleListRows(footer, 2))...)
	default:
		for _, group := range g.Items {
			rows = append(rows, fmt.Sprintf("%s · %d links", group.Name, len(group.URLs)))
		}
		rows = visibleMusicGroupRows(rows, g.Index, m.visibleListRows(footer, 1))
		if len(rows) == 0 {
			rows = append(rows, "No Music Links collections.")
		}
	}
	if g.Status != "" {
		rows = append(rows, g.Status)
	}
	return ui.RenderWrappedControls("MUSIC LINK COLLECTIONS", rows, m.Width, footer)
}

func visibleMusicGroupRows(rows []string, index, count int) []string {
	start := min(max(0, index-count/2), max(0, len(rows)-count))
	result := slices.Clone(rows[start:min(start+count, len(rows))])
	if index >= start && index-start < len(result) {
		result[index-start] = "▶ " + result[index-start]
	}
	return result
}
