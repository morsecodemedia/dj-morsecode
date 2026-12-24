package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type homeLayout struct {
	Order  []string
	Hidden []string
}

type homeLayoutEditor struct {
	Open   bool
	Index  int
	Rows   []homeItem
	Draft  homeLayout
	Status string
}

func (item homeItem) layoutID() string {
	switch item.Action {
	case controls.ActionResumeDJSet:
		return "resume dj set"
	case controls.ActionSuggestedIntent:
		return "suggested now"
	default:
		return strings.ToLower(item.Label)
	}
}

func homeLayoutPath() (string, error) {
	root, err := os.UserConfigDir()
	return filepath.Join(root, "dj-morsecode", "home-layout.json"), err
}

func readHomeLayout() (homeLayout, error) {
	path, err := homeLayoutPath()
	if err != nil {
		return homeLayout{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return homeLayout{}, nil
	}
	if err != nil {
		return homeLayout{}, err
	}
	var layout homeLayout
	err = json.Unmarshal(data, &layout)
	return layout, err
}

func (layout homeLayout) arrange(items []homeItem, includeHidden bool) []homeItem {
	rows := make([]homeItem, 0, len(items))
	for _, id := range layout.Order {
		index := slices.IndexFunc(items, func(item homeItem) bool { return id == item.layoutID() })
		if index >= 0 && !slices.ContainsFunc(rows, func(item homeItem) bool { return id == item.layoutID() }) {
			rows = append(rows, items[index])
		}
	}
	for _, item := range items {
		if !slices.Contains(layout.Order, item.layoutID()) {
			rows = append(rows, item)
		}
	}
	if !includeHidden {
		rows = slices.DeleteFunc(rows, func(item homeItem) bool {
			return item.Action != controls.ActionResumeRadioInterlude && slices.Contains(layout.Hidden, item.layoutID())
		})
	}
	return rows
}

func (m model) openHomeLayout() model {
	m.HomeLayoutEditor = homeLayoutEditor{Open: true, Draft: homeLayout{
		Order: slices.Clone(m.HomeLayout.Order), Hidden: slices.Clone(m.HomeLayout.Hidden),
	}}
	m.HomeLayoutEditor.Rows = m.HomeLayout.arrange(m.homeActions(), true)
	return m
}

func (m model) updateHomeLayout(key string) model {
	view := &m.HomeLayoutEditor
	if len(view.Rows) == 0 {
		return m
	}
	id := view.Rows[view.Index].layoutID()
	switch key {
	case "esc":
		view.Open = false
	case "up", "k":
		view.Index = max(0, view.Index-1)
	case "down", "j":
		view.Index = min(len(view.Rows)-1, view.Index+1)
	case " ":
		if view.Rows[view.Index].Action == controls.ActionResumeRadioInterlude {
			break
		}
		if index := slices.Index(view.Draft.Hidden, id); index >= 0 {
			view.Draft.Hidden = slices.Delete(view.Draft.Hidden, index, index+1)
		} else {
			view.Draft.Hidden = append(view.Draft.Hidden, id)
		}
	case "[", "]", "p":
		target := 0
		switch key {
		case "[":
			target = max(0, view.Index-1)
		case "]":
			target = min(len(view.Rows)-1, view.Index+1)
		}
		item := view.Rows[view.Index]
		view.Rows = slices.Delete(view.Rows, view.Index, view.Index+1)
		view.Rows = slices.Insert(view.Rows, target, item)
		view.Index = target
	case "r":
		view.Draft = homeLayout{}
		view.Rows = m.homeActions()
		view.Index = 0
	case "s":
		available := make(map[string]bool)
		for _, row := range view.Rows {
			available[row.layoutID()] = true
		}
		view.Draft.Order = slices.DeleteFunc(view.Draft.Order, func(id string) bool { return available[id] })
		for _, row := range view.Rows {
			view.Draft.Order = append(view.Draft.Order, row.layoutID())
		}
		path, err := homeLayoutPath()
		baseline := m.persistedProfile()
		if err == nil {
			err = saveReviewedPreference(path, readHomeLayout, baseline.Home, view.Draft)
		}
		if err != nil {
			view.Status = err.Error()
			break
		}
		baseline.Home = view.Draft
		m.setProfileBaseline(baseline)
		m.HomeLayout = view.Draft
		m.HomeIndex = 0
		view.Open = false
	}
	return m
}

func (m model) renderHomeLayout() string {
	v := m.HomeLayoutEditor
	const footer = "↑/↓ select • [/] move • p pin to top • space show/hide • r reset • s save • esc cancel"
	count := m.visibleListRows(footer, 1)
	start := min(max(0, v.Index-count/2), max(0, len(v.Rows)-count))
	var lines []string
	for i, item := range v.Rows[start:min(start+count, len(v.Rows))] {
		line := item.Label
		if slices.Contains(v.Draft.Hidden, item.layoutID()) {
			line += " · hidden"
		}
		if i+start == v.Index {
			line = "▶ " + line
		}
		lines = append(lines, line)
	}
	if v.Status != "" {
		lines = append(lines, v.Status)
	}
	return ui.RenderWrappedControls("CUSTOMIZE HOME", lines, m.Width, footer)
}
