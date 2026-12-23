package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type radioProgram struct {
	Title, Description string
	Start, End         time.Time
}

type stationSchedule struct {
	TimeZone  string
	UpdatedAt time.Time
	Programs  []radioProgram
}

type showGuide struct {
	Open      bool
	Index     int
	Request   uint64
	Stations  []radio.Station
	Schedule  stationSchedule
	CheckedAt time.Time
	Cancel    context.CancelFunc
	Status    string
}

type scheduleResult struct {
	Request  uint64
	Schedule stationSchedule
	Err      error
}

func fetchStationSchedule(ctx context.Context, address string) (stationSchedule, error) {
	url, err := remote.URL(address, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url.String(), nil)
	if err != nil {
		return stationSchedule{}, err
	}
	client := remote.Client(8*time.Second, "")
	defer client.CloseIdleConnections()
	response, err := client.Do(req)
	if err != nil {
		return stationSchedule{}, errors.New("Schedule publisher unavailable.")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return stationSchedule{}, fmt.Errorf("Schedule publisher returned HTTP %d.", response.StatusCode)
	}
	document, err := remote.ReadLimit(response.Body, 1<<20)
	if err != nil {
		return stationSchedule{}, err
	}
	var schedule stationSchedule
	if err := json.Unmarshal(document, &schedule); err != nil {
		return stationSchedule{}, errors.New("Invalid schedule JSON.")
	}
	if _, err := time.LoadLocation(schedule.TimeZone); err != nil || schedule.TimeZone == "" {
		return stationSchedule{}, errors.New("Schedule needs an IANA time zone.")
	}
	schedule.Programs = slices.DeleteFunc(schedule.Programs, func(p radioProgram) bool { return ui.PlainLine(p.Title) == "" || !p.Start.Before(p.End) })
	slices.SortStableFunc(schedule.Programs, func(a, b radioProgram) int { return a.Start.Compare(b.Start) })
	return schedule, nil
}

func (m model) openRadioShowGuide() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	stations := slices.Clone(radio.Stations)
	stations = slices.DeleteFunc(stations, func(s radio.Station) bool { return s.ScheduleURL == "" || m.HiddenStations.Contains(s.ID) })
	v := &m.ShowGuide
	v.Open, v.Index, v.Stations, v.Status = true, 0, stations, ""
	if len(stations) == 0 {
		return m, nil
	}
	for i, s := range stations {
		if s.ID == m.CurrentStationID {
			v.Index = i
			break
		}
	}
	return m.refreshShowGuide()
}

func (m model) refreshShowGuide() (tea.Model, tea.Cmd) {
	v := &m.ShowGuide
	if v.Cancel != nil {
		v.Cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	v.Request++
	v.Cancel, v.Status = cancel, "Loading publisher schedule…"
	v.Schedule, v.CheckedAt = stationSchedule{}, time.Time{}
	request, url := v.Request, v.Stations[v.Index].ScheduleURL
	return m, func() tea.Msg {
		schedule, err := fetchStationSchedule(ctx, url)
		return scheduleResult{request, schedule, err}
	}
}

func (m model) updateShowGuideResult(msg scheduleResult) model {
	v := &m.ShowGuide
	if !v.Open || msg.Request != v.Request || v.Cancel == nil {
		return m
	}
	v.Cancel()
	v.Cancel = nil
	v.CheckedAt = time.Now()
	v.Schedule, v.Status = msg.Schedule, ""
	if msg.Err != nil {
		v.Status = msg.Err.Error()
	}
	return m
}

func (m model) updateShowGuide(key string) (tea.Model, tea.Cmd) {
	v := &m.ShowGuide
	if key == "esc" {
		if v.Cancel != nil {
			v.Cancel()
			v.Cancel = nil
		}
		v.Open = false
		return m, nil
	}
	if len(v.Stations) == 0 {
		return m, nil
	}
	next := v.Index
	switch key {
	case "down", "j":
		next = min(len(v.Stations)-1, next+1)
	case "up", "k":
		next = max(0, next-1)
	case "r":
		return m.refreshShowGuide()
	case "enter":
		tuned, started := m.loadStation(v.Stations[v.Index])
		if started {
			if v.Cancel != nil {
				v.Cancel()
			}
			tuned.ShowGuide.Open, tuned.ShowGuide.Cancel = false, nil
			tuned = tuned.cancelActiveDJSet()
			tuned.ActiveIntent = radio.Intent{}
			tuned.FailedStationIDs = nil
		}
		return tuned, nil
	}
	if next == v.Index {
		return m, nil
	}
	v.Index = next
	return m.refreshShowGuide()
}

func (m model) renderShowGuide() string {
	v := m.ShowGuide
	const footer = "↑/↓ station • enter tune • r refresh • esc back"
	if len(v.Stations) == 0 {
		return ui.RenderWrappedControls("RADIO SHOW GUIDE", []string{"No stations have a configured publisher schedule."}, m.Width, footer)
	}
	rows := []string{fmt.Sprintf("%d/%d  %s", v.Index+1, len(v.Stations), v.Stations[v.Index].Name)}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	if loc, err := time.LoadLocation(v.Schedule.TimeZone); err == nil && v.Schedule.TimeZone != "" {
		now := time.Now()
		freshness := "Publisher update time unavailable"
		if !v.Schedule.UpdatedAt.IsZero() {
			freshness = "Updated " + v.Schedule.UpdatedAt.In(loc).Format("Jan 2 15:04 MST")
		}
		if !v.CheckedAt.IsZero() {
			freshness += " · checked " + v.CheckedAt.In(loc).Format("15:04 MST")
		}
		rows = append(rows, v.Schedule.TimeZone+" · "+freshness)
		current, next := "No listing", "No listing"
		for _, p := range v.Schedule.Programs {
			if now.Before(p.Start) {
				next = p.Start.In(loc).Format("15:04") + "  " + ui.PlainLine(p.Title)
				break
			}
			if now.Before(p.End) {
				current = ui.PlainLine(p.Title)
			}
		}
		rows = append(rows, "Now  "+current, "Up next  "+next)
	}
	return ui.RenderWrappedControls("RADIO SHOW GUIDE", rows, m.Width, footer)
}
