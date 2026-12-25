package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type followedRadioShow struct {
	StationID, ShowID, Title string
	ReminderMinutes          int `json:",omitempty"`
}

type followedRadioShowView struct {
	Open    bool
	Index   int
	Items   []followedRadioShow
	Next    radioProgram
	Request uint64
	Cancel  context.CancelFunc
	Status  string
}

type followedRadioScheduleMsg struct {
	Request  uint64
	Schedule stationSchedule
	Err      error
}

func followedRadioPath() (string, error) {
	root, err := os.UserConfigDir()
	return filepath.Join(root, "dj-morsecode", "followed-radio-shows.json"), err
}

func readFollowedRadioShows() ([]followedRadioShow, error) {
	path, err := followedRadioPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []followedRadioShow
	err = json.Unmarshal(data, &items)
	return items, err
}

func showMatches(item followedRadioShow, program radioProgram) bool {
	if item.ShowID != "" && program.ShowID != "" {
		return item.ShowID == program.ShowID
	}
	return strings.EqualFold(item.Title, program.Title)
}

func (m model) followGuideProgram() model {
	v := &m.ShowGuide
	if len(v.Stations) == 0 || len(v.Schedule.Programs) == 0 {
		return m
	}
	program := v.Schedule.Programs[min(v.Program, len(v.Schedule.Programs)-1)]
	item := followedRadioShow{StationID: v.Stations[v.Index].ID, ShowID: program.ShowID, Title: ui.PlainLine(program.Title)}
	path, err := followedRadioPath()
	if err == nil {
		err = withStateLock(path, func() error {
			items, err := readFollowedRadioShows()
			if err != nil {
				return err
			}
			if i := slices.IndexFunc(items, func(old followedRadioShow) bool { return old.StationID == item.StationID && showMatches(old, program) }); i >= 0 {
				items = slices.Delete(items, i, i+1)
				v.Status = "Unfollowed " + item.Title + "."
			} else {
				items = append(items, item)
				v.Status = "Following " + item.Title + "."
			}
			return saveStateJSON(path, items)
		})
	}
	if err != nil {
		v.Status = err.Error()
	}
	return m
}

func (m model) openFollowedRadioShows() (tea.Model, tea.Cmd) {
	items, err := readFollowedRadioShows()
	request := m.FollowedRadioShows.Request
	m.FollowedRadioShows = followedRadioShowView{Open: true, Items: items, Request: request}
	if err != nil {
		m.FollowedRadioShows.Status = err.Error()
	}
	return m.refreshFollowedRadioShow()
}

func (m model) refreshFollowedRadioShow() (tea.Model, tea.Cmd) {
	v := &m.FollowedRadioShows
	if v.Cancel != nil {
		v.Cancel()
		v.Cancel = nil
	}
	v.Next = radioProgram{}
	if len(v.Items) == 0 {
		return m, nil
	}
	station, ok := radio.Find(v.Items[v.Index].StationID)
	if !ok || guideScheduleURL(*station) == "" {
		v.Status = "The station’s schedule is unavailable."
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	v.Request++
	v.Cancel, v.Status = cancel, "Fetching next airing…"
	request, address := v.Request, guideScheduleURL(*station)
	return m, func() tea.Msg {
		data, err := fetchStationSchedule(ctx, address, true)
		return followedRadioScheduleMsg{request, data, err}
	}
}

func (m model) receiveFollowedRadioShow(msg followedRadioScheduleMsg) model {
	v := &m.FollowedRadioShows
	if !v.Open || v.Cancel == nil || msg.Request != v.Request {
		return m
	}
	v.Cancel()
	v.Cancel = nil
	if msg.Err != nil {
		v.Status = msg.Err.Error()
		return m
	}
	now := time.Now()
	loc, _ := time.LoadLocation(msg.Schedule.TimeZone)
	if loc == nil {
		loc = time.Local
	}
	item := v.Items[v.Index]
	onAir := slices.ContainsFunc(msg.Schedule.Programs, func(p radioProgram) bool {
		return !p.Start.After(now) && p.End.After(now) && showMatches(item, p)
	})
	index := slices.IndexFunc(msg.Schedule.Programs, func(p radioProgram) bool {
		return p.Start.After(now) && showMatches(item, p)
	})
	v.Status = "No airing in the publisher’s current schedule."
	if index >= 0 {
		v.Next = msg.Schedule.Programs[index]
		v.Status = "Next airing · " + v.Next.Start.In(loc).Format("Mon Jan 2 15:04 MST")
		if !msg.Schedule.CachedAt.IsZero() {
			v.Status += " · cached"
		}
	}
	if onAir {
		if index >= 0 {
			v.Status = "On air now · " + v.Status
		} else {
			v.Status = "On air now"
		}
	}
	return m
}

func (m model) updateFollowedRadioShows(key string) (tea.Model, tea.Cmd) {
	v := &m.FollowedRadioShows
	if key == "esc" {
		if v.Cancel != nil {
			v.Cancel()
			v.Cancel = nil
		}
		v.Open = false
		return m, nil
	}
	if len(v.Items) == 0 {
		return m, nil
	}
	i := v.Index
	switch key {
	case "c":
		return m.openShowCalendar()
	case "n":
		return m.cycleShowReminder(), nil
	case "r":
		return m.refreshFollowedRadioShow()
	case "up", "k":
		v.Index = max(0, i-1)
	case "down", "j":
		v.Index = min(len(v.Items)-1, i+1)
	case "enter":
		station, ok := radio.Find(v.Items[i].StationID)
		if !ok {
			return m, nil
		}
		next, started := m.loadStation(*station)
		if started {
			if v.Cancel != nil {
				v.Cancel()
			}
			next.FollowedRadioShows.Open, next.FollowedRadioShows.Cancel = false, nil
			if next.ShowGuide.Cancel != nil {
				next.ShowGuide.Cancel()
				next.ShowGuide.Cancel = nil
			}
			next.ShowGuide.Open = false
			next = next.cancelActiveDJSet()
			next.ActiveIntent = radio.Intent{}
			next.FailedStationIDs = nil
		}
		return next, nil
	}
	if i != v.Index {
		return m.refreshFollowedRadioShow()
	}
	return m, nil
}

func (m model) renderFollowedRadioShows() string {
	v := m.FollowedRadioShows
	const footer = "↑/↓ show • ↵ tune • c calendar • n reminder • r refresh • esc"
	var rows []string
	if len(v.Items) == 0 {
		rows = append(rows, "Follow programs with f in the Radio Show Guide.")
	}
	count := m.visibleListRows(footer, 1)
	start := min(max(0, v.Index-count/2), max(0, len(v.Items)-count))
	for i, item := range v.Items[start:min(start+count, len(v.Items))] {
		row := item.Title
		if item.ReminderMinutes > 0 {
			row += fmt.Sprintf(" · %dm reminder", item.ReminderMinutes)
		}
		if station, ok := radio.Find(item.StationID); ok {
			row += " · " + station.Name
		}
		if start+i == v.Index {
			row = "▶ " + row
		}
		rows = append(rows, row)
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("FOLLOWED RADIO SHOWS", rows, m.Width, footer)
}

func (m model) cycleShowReminder() model {
	v := &m.FollowedRadioShows
	selected := v.Items[v.Index]
	path, err := followedRadioPath()
	if err == nil {
		err = withStateLock(path, func() error {
			items, err := readFollowedRadioShows()
			if err != nil {
				return err
			}
			index := slices.IndexFunc(items, func(old followedRadioShow) bool {
				return old.StationID == selected.StationID && showMatches(old, radioProgram{ShowID: selected.ShowID, Title: selected.Title})
			})
			if index < 0 {
				return errStateChanged
			}
			options := []int{0, 5, 15, 30}
			items[index].ReminderMinutes = options[(slices.Index(options, items[index].ReminderMinutes)+1)%len(options)]
			if err := saveStateJSON(path, items); err != nil {
				return err
			}
			v.Items, v.Index = items, index
			v.Status = "Reminder updated."
			return nil
		})
	}
	if err != nil {
		v.Status = err.Error()
	}
	m.ShowCalendar.LastFetch = time.Time{}
	return m
}
