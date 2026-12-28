package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type smartQueueRule struct {
	Name, Folder                   string
	Genre, MaxMinutes, UnheardDays string `json:",omitempty"`
	SavedTracks                    bool
	ExcludeArtists, ExcludeGenres  string `json:",omitempty"`
}

type smartQueueView struct {
	Open, Editing, Review bool
	Index, Field          int
	Request               uint64
	Cancel                context.CancelFunc
	Items                 []smartQueueRule
	Draft                 smartQueueRule
	Preview               []source.MediaItem
	Status                string
}

type smartQueueResult struct {
	Request uint64
	Items   []source.MediaItem
	Err     error
}

func smartQueuePath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "smart-queues.json"), err
}

func (m model) openSmartQueues() model {
	m = m.leaveCommandMode()
	view := smartQueueView{Open: true, Request: m.SmartQueues.Request + 1}
	path, err := smartQueuePath()
	if err == nil {
		data, readErr := os.ReadFile(path)
		if readErr == nil {
			err = json.Unmarshal(data, &view.Items)
		} else if !errors.Is(readErr, os.ErrNotExist) {
			err = readErr
		}
	}
	if err != nil {
		view.Status = err.Error()
	}
	m.SmartQueues = view
	return m
}

func (m model) generateSmartQueue(rule smartQueueRule) (tea.Model, tea.Cmd) {
	v := &m.SmartQueues
	identity := func(artist, title string) string {
		return strings.ToLower(strings.Join(strings.Fields(artist), " ") + "\x00" + strings.Join(strings.Fields(title), " "))
	}
	heard, heardNames := make(map[string]bool), make(map[string]bool)
	days, _ := strconv.Atoi(rule.UnheardDays)
	if days == 0 && rule.SavedTracks {
		days = 30
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	for _, entry := range m.listeningEntries() {
		if entry.Kind == history.KindMedia {
			if days == 0 || entry.PlayedAt.After(cutoff) {
				heard[progressKey(entry.Media)] = true
			}
			if entry.PlayedAt.After(cutoff) {
				heardNames[identity(entry.Media.Artist, entry.Media.Title)] = true
			}
		} else if entry.Kind == history.KindTrack && entry.PlayedAt.After(cutoff) {
			heardNames[identity(entry.Artist, entry.Title)] = true
		}
	}
	if rule.SavedTracks {
		v.Preview = nil
		for _, saved := range m.savedTracks() {
			if heardNames[identity(saved.Artist, saved.Title)] {
				continue
			}
			for _, item := range append([]source.MediaItem{saved.Media}, saved.Alternates...) {
				if _, err := m.mediaPlaybackAddress(item); err == nil && rule.matchesMetadata(item) {
					v.Preview = append(v.Preview, item)
					break
				}
			}
		}
		v.Status, v.Review, v.Index = rule.explain(), true, 0
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	v.Cancel, v.Status = cancel, "Reading local music folders…"
	v.Draft = rule
	v.Request++
	request := v.Request
	return m, func() tea.Msg {
		items, err := m.discoverLocalItems(ctx)
		index := loadLocalIndex(localIndexPath())
		for i, item := range items {
			if entry, ok := index[item.Ref.URI]; ok {
				items[i] = entry.Item
			}
		}
		folder := filepath.ToSlash(filepath.Clean(rule.Folder))
		items = slices.DeleteFunc(items, func(item source.MediaItem) bool {
			return item.Kind != source.MediaTrack || heard[progressKey(item)] || !rule.matchesMetadata(item) ||
				rule.Folder != "" && !strings.HasPrefix(item.Ref.ID, folder+"/")
		})
		return smartQueueResult{request, items[:min(1000, len(items))], err}
	}
}

func (m model) receiveSmartQueue(msg smartQueueResult) model {
	v := &m.SmartQueues
	if !v.Open || v.Request != msg.Request || v.Cancel == nil {
		return m
	}
	v.Cancel()
	v.Cancel = nil
	v.Review, v.Preview, v.Status, v.Index = true, msg.Items, v.Draft.explain(), 0
	if msg.Err != nil {
		v.Status = safeDiagnostic(msg.Err.Error())
	}
	return m
}

func (m model) updateSmartQueues(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.SmartQueues
	k := key.String()
	if k == "esc" {
		switch {
		case v.Cancel != nil:
			v.Cancel()
			v.Cancel = nil
			v.Status = ""
		case v.Review:
			v.Review = false
			v.Index = 0
		case v.Editing:
			v.Editing = false
		default:
			v.Open = false
		}
		return m, nil
	}
	if v.Cancel != nil {
		return m, nil
	}
	if v.Editing {
		switch k {
		case "tab":
			v.Field = (v.Field + 1) % 6
		case "enter":
			v.Draft.Name = strings.TrimSpace(v.Draft.Name)
			if !validQueueName(v.Draft.Name) || v.Draft.Folder != "" && !filepath.IsLocal(v.Draft.Folder) {
				v.Status = "Provide a queue name and an optional relative folder."
				break
			}
			if !validRuleNumber(v.Draft.MaxMinutes, 600) || !validRuleNumber(v.Draft.UnheardDays, 3650) {
				v.Status = "Use whole numbers for the duration and listening window."
				break
			}
			items := append(slices.Clone(v.Items), v.Draft)
			if slices.ContainsFunc(v.Items, func(item smartQueueRule) bool { return strings.EqualFold(item.Name, v.Draft.Name) }) {
				v.Status = "That rule name is already used."
				break
			}
			path, err := smartQueuePath()
			if err == nil {
				err = saveStateJSON(path, items)
			}
			if err != nil {
				v.Status = err.Error()
				break
			}
			v.Items, v.Editing, v.Index, v.Status = items, false, len(items)-1, ""
		default:
			switch v.Field {
			case 0:
				v.Draft.Name = editLine(v.Draft.Name, key)
			case 1:
				if k == " " {
					v.Draft.SavedTracks = !v.Draft.SavedTracks
				}
			case 2:
				v.Draft.Folder = editLine(v.Draft.Folder, key)
			case 3:
				v.Draft.Genre = editLine(v.Draft.Genre, key)
			case 4:
				v.Draft.MaxMinutes = editLine(v.Draft.MaxMinutes, key)
			case 5:
				v.Draft.UnheardDays = editLine(v.Draft.UnheardDays, key)
			}
		}
		return m, nil
	}
	count := len(v.Items)
	if v.Review {
		count = len(v.Preview)
	}
	switch k {
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(max(0, count-1), v.Index+1)
	case "n":
		if !v.Review {
			v.Editing, v.Field, v.Draft = true, 0, smartQueueRule{}
		}
	case "enter":
		if v.Review {
			if count > 0 && m.replaceMediaQueue(v.Preview) {
				v.Open = false
				m.MediaQueueOpen = true
			}
		} else if count > 0 {
			return m.generateSmartQueue(v.Items[v.Index])
		}
	}
	return m, nil
}

func (m model) renderSmartQueues() string {
	v := m.SmartQueues
	title, footer := "SMART QUEUES", "n new rule • enter preview • ↑/↓ select • esc back"
	var rows []string
	switch {
	case v.Editing:
		kind := "Unplayed local tracks"
		if v.Draft.SavedTracks {
			kind = "Saved tracks unheard for 30 days"
		}
		rows = []string{"Name  " + v.Draft.Name, "Rule  " + kind, "Optional relative folder  " + v.Draft.Folder, "Genre  " + v.Draft.Genre, "Max minutes  " + v.Draft.MaxMinutes, "Unheard days  " + v.Draft.UnheardDays}
		rows[v.Field] = "▶ " + rows[v.Field]
		footer = "tab field • space change rule • enter save • esc cancel"
	case v.Review:
		title, footer = "REVIEW SMART QUEUE", "enter replace upcoming queue • ↑/↓ scroll • esc back"
		rows = append(rows, fmt.Sprintf("%d matching tracks", len(v.Preview)))
		rows = append(rows, mediaRows(v.Preview, v.Index, m.visibleListRows(footer, 2), true)...)
	default:
		count := m.visibleListRows(footer, 1)
		start := min(max(0, v.Index-count/2), max(0, len(v.Items)-count))
		for i, item := range v.Items[start:min(start+count, len(v.Items))] {
			line := item.Name
			if start+i == v.Index {
				line = "▶ " + line
			}
			rows = append(rows, line)
		}
		if len(rows) == 0 {
			rows = append(rows, "No saved queue rules.")
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}

func validRuleNumber(text string, limit int) bool {
	value, err := strconv.Atoi(text)
	return text == "" || err == nil && value > 0 && value <= limit
}

func (rule smartQueueRule) matchesMetadata(item source.MediaItem) bool {
	minutes, _ := strconv.Atoi(rule.MaxMinutes)
	if smartQueueExcluded(rule.ExcludeArtists, item.Artist) {
		return false
	}
	for _, genre := range strings.Split(item.Genre, ",") {
		if smartQueueExcluded(rule.ExcludeGenres, genre) {
			return false
		}
	}
	return (rule.Genre == "" || slices.ContainsFunc(strings.Split(item.Genre, ","), func(genre string) bool {
		return strings.EqualFold(strings.TrimSpace(genre), strings.TrimSpace(rule.Genre))
	})) &&
		(minutes <= 0 || item.Duration > 0 && item.Duration <= time.Duration(minutes)*time.Minute)
}

func smartQueueExcluded(list, value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && slices.ContainsFunc(strings.Split(list, "|"), func(entry string) bool {
		return strings.EqualFold(strings.TrimSpace(entry), value)
	})
}

func (rule smartQueueRule) explain() string {
	source := "Available local tracks"
	if rule.SavedTracks {
		source = "Available Saved Tracks"
	}
	if rule.Genre != "" {
		source += " · " + rule.Genre
	}
	if rule.MaxMinutes != "" {
		source += " · up to " + rule.MaxMinutes + " min"
	}
	if rule.UnheardDays != "" {
		source += " · unheard for " + rule.UnheardDays + " days"
	} else if rule.SavedTracks {
		source += " · unheard for 30 days"
	} else {
		source += " · unplayed"
	}
	if rule.ExcludeArtists != "" {
		source += " · excluding artists " + rule.ExcludeArtists
	}
	if rule.ExcludeGenres != "" {
		source += " · excluding genres " + rule.ExcludeGenres
	}
	return source
}
