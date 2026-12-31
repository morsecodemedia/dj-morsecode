package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type radioProgram struct {
	Title, Description               string
	Presenter, Language, Topic       string
	ShowID, AiringID, OriginalSeries string
	OriginalStart                    time.Time
	Start, End                       time.Time
	Cancelled                        bool
	PublisherDated                   bool `json:",omitempty"`
}

type stationSchedule struct {
	TimeZone  string
	Publisher string
	UpdatedAt time.Time
	CachedAt  time.Time `json:"-"`
	Programs  []radioProgram
}

type showGuide struct {
	Open           bool
	Index, Program int
	Request        uint64
	Stations       []radio.Station
	Schedule       stationSchedule
	CheckedAt      time.Time
	Cancel         context.CancelFunc
	Status         string
}

type scheduleResult struct {
	Request  uint64
	Schedule stationSchedule
	Err      error
}

func fetchPublisherSchedule(ctx context.Context, address string, week ...bool) (stationSchedule, error) {
	url, err := remote.URL(address, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	if provider := scheduleAdapter(address); provider != nil {
		return provider.read(ctx, time.Now(), week...)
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
	return decodeStationSchedule(document, response.Header.Get("Content-Type"), time.Now())
}

func decodeStationSchedule(document []byte, kind string, now time.Time) (stationSchedule, error) {
	text := strings.TrimPrefix(strings.TrimSpace(string(document)), "\ufeff")
	if strings.HasPrefix(text, "BEGIN:VCALENDAR") || strings.HasPrefix(strings.ToLower(kind), "text/calendar") {
		schedule, err := importedCalendarScheduleRange(text, now.AddDate(0, 0, -1), now.AddDate(0, 0, 31))
		if err != nil {
			return stationSchedule{}, err
		}
		schedule.Publisher = "Publisher iCalendar"
		schedule.TimeZone = now.Location().String()
		schedule.UpdatedAt = now
		return schedule, nil
	}
	var schedule stationSchedule
	if err := json.Unmarshal(document, &schedule); err != nil {
		return stationSchedule{}, errors.New("Invalid schedule JSON.")
	}
	for i := range schedule.Programs {
		schedule.Programs[i].PublisherDated = true
	}
	return normalizeStationSchedule(schedule)
}

func normalizeStationSchedule(schedule stationSchedule) (stationSchedule, error) {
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
	stations = slices.DeleteFunc(stations, func(s radio.Station) bool { return guideScheduleURL(s) == "" || m.HiddenStations.Contains(s.ID) })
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
	v.Program = 0
	request, url := v.Request, guideScheduleURL(v.Stations[v.Index])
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
	if !msg.Schedule.CachedAt.IsZero() {
		v.Status = "Cached schedule · last checked " + msg.Schedule.CachedAt.Local().Format("Jan 2 15:04")
	}
	if i := slices.IndexFunc(msg.Schedule.Programs, func(p radioProgram) bool { return p.End.After(v.CheckedAt) }); i >= 0 {
		v.Program = i
	} else if len(msg.Schedule.Programs) > 0 {
		v.Status = "Publisher listings have expired. Refresh for the latest schedule."
	}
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
	case "left":
		v.Program = max(0, v.Program-1)
	case "right":
		v.Program = min(max(0, len(v.Schedule.Programs)-1), v.Program+1)
	case "f":
		return m.followGuideProgram(), nil
	case "b":
		return m.openFollowedRadioShows()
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
	footer := "↑/↓ station • ←/→ show • f follow • b followed • enter tune • r refresh • esc back"
	compact := m.Height > 0 && m.Height <= 9
	if compact {
		footer = "↑↓ station ←→ show • f follow • b list • ↵ tune • r refresh • esc"
	}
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
		if v.Schedule.Publisher != "" && !compact {
			rows = append(rows, v.Schedule.Publisher)
		}
		if !compact {
			rows = append(rows, v.Schedule.TimeZone+" · "+freshness)
		}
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
		if !compact {
			rows = append(rows, "Now  "+current, "Up next  "+next)
		}
		if len(v.Schedule.Programs) > 0 {
			p := v.Schedule.Programs[v.Program]
			rows = append(rows, "▶ "+p.Start.In(loc).Format("Mon 15:04")+"  "+ui.PlainLine(p.Title))
		}
	}
	return ui.RenderWrappedControls("RADIO SHOW GUIDE", rows, m.Width, footer)
}
