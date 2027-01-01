package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type unifiedCalendar struct {
	date                                    time.Time
	rangeName, source, query, station, host string
	followed                                bool
	rows                                    []agendaEntry
	index, unavailable                      int
	details, loading                        bool
	status                                  string
	request                                 uint64
	videoCheck                              time.Time
	form                                    *calendarForm
}

type unifiedCalendarLoaded struct {
	request     uint64
	rows        []agendaEntry
	unavailable int
	status      string
	err         error
}

type calendarActionResult struct {
	err    error
	status string
	reload bool
}

func (m model) loadUnifiedCalendar(refresh bool, selectedStation string, now time.Time) (model, tea.Cmd) {
	view := m.ShowCalendar.Agenda
	m.ShowCalendar.AgendaRequest++
	view.request = m.ShowCalendar.AgendaRequest
	request := view.request
	args := []string{view.date.Format(time.DateOnly), view.rangeName}
	if view.source != "" {
		args = append(args, view.source)
	}
	if view.query != "" {
		args = append(args, "--search", view.query)
	}
	filterStation, host, followed := view.station, view.host, view.followed
	key := strings.TrimSpace(os.Getenv(agendaVideoKeyEnv))
	syncVideo := key != "" && (refresh || now.Sub(view.videoCheck) >= agendaVideoRefreshInterval)
	if syncVideo {
		view.videoCheck = now
	}
	view.loading = true
	view.status = "Loading schedule…"
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		var status string
		var work sync.WaitGroup
		var radioFailures int
		var videoErr error
		if refresh && selectedStation != ":youtube" {
			work.Go(func() { radioFailures = refreshAgendaStations(ctx, selectedStation) })
		}
		if syncVideo {
			work.Go(func() { videoErr = syncAgendaVideos(ctx, key, now, selectedStation == ":youtube") })
		}
		work.Wait()
		if radioFailures > 0 {
			status = fmt.Sprintf("%d station schedules could not refresh.", radioFailures)
		}
		if videoErr != nil {
			status = appendPlaybackStatus(status, videoErr.Error())
		}
		rows, unavailable, err := collectShowAgenda(args, now)
		rows = slices.DeleteFunc(rows, func(row agendaEntry) bool {
			return followed && !row.Followed ||
				filterStation != "" && (row.Kind != "radio" || !calendarContains(row.Source+" "+row.StationName, filterStation)) ||
				host != "" && !calendarContains(row.Presenter, host)
		})
		return unifiedCalendarLoaded{request, rows, unavailable, status, err}
	}
}

func calendarContains(value, substring string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(substring))
}

func refreshAgendaStations(ctx context.Context, selected string) int {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return 1
	}
	var addresses []string
	for _, station := range catalog.Stations() {
		if selected != "" && selected != station.ID {
			continue
		}
		address := guideScheduleURL(station)
		if address != "" && !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}
	var work sync.WaitGroup
	var failures atomic.Int64
	jobs := make(chan string, len(addresses))
	for _, address := range addresses {
		jobs <- address
	}
	close(jobs)
	for range min(4, len(addresses)) {
		work.Go(func() {
			for address := range jobs {
				if _, err := fetchStationSchedule(ctx, address, true); err != nil {
					failures.Add(1)
				}
			}
		})
	}
	work.Wait()
	return int(failures.Load())
}

func (m model) receiveUnifiedCalendar(msg unifiedCalendarLoaded) model {
	view := m.ShowCalendar.Agenda
	if view == nil || view.request != msg.request {
		return m
	}
	view.loading = false
	view.status = msg.status
	if msg.err != nil {
		view.status = "Could not load agenda: " + msg.err.Error()
		return m
	}
	id := view.selected().ID
	view.rows, view.unavailable = msg.rows, msg.unavailable
	view.index = min(view.index, max(0, len(view.rows)-1))
	if next := slices.IndexFunc(view.rows, func(r agendaEntry) bool { return r.ID == id }); next >= 0 {
		view.index = next
	}
	return m
}

func (v *unifiedCalendar) selected() agendaEntry {
	if v.index >= 0 && v.index < len(v.rows) {
		return v.rows[v.index]
	}
	return agendaEntry{}
}

func (m model) updateUnifiedCalendar(msg tea.KeyMsg, now time.Time) (tea.Model, tea.Cmd) {
	v := m.ShowCalendar.Agenda
	if v.form != nil {
		return m.updateCalendarForm(msg, now)
	}
	if m.ShowCalendar.Lineup != nil {
		return m.updateScheduleLineup(msg.String(), now)
	}
	row := v.selected()
	switch msg.String() {
	case "esc":
		if v.details {
			v.details = false
		} else {
			m.ShowCalendar.Open = false
			m.ShowCalendar.Agenda = nil
		}
	case "up", "k":
		v.index = max(0, v.index-1)
	case "down", "j":
		v.index = min(v.index+1, max(0, len(v.rows)-1))
	case "d", "w", "m":
		v.rangeName = map[string]string{"d": "day", "w": "week", "m": "month"}[msg.String()]
		return m.loadUnifiedCalendar(false, "", now)
	case "left", "[", "right", "]", "t":
		step := 1
		if msg.String() == "left" || msg.String() == "[" {
			step = -1
		}
		switch {
		case msg.String() == "t":
			v.date = now
		case v.rangeName == "month":
			v.date = time.Date(v.date.Year(), v.date.Month()+time.Month(step), 1, 0, 0, 0, 0, v.date.Location())
		case v.rangeName == "week":
			v.date = v.date.AddDate(0, 0, 7*step)
		default:
			v.date = v.date.AddDate(0, 0, step)
		}
		return m.loadUnifiedCalendar(false, "", now)
	case "f":
		v.followed = !v.followed
		return m.loadUnifiedCalendar(false, "", now)
	case "s":
		sources := []string{"", "radio", "youtube", "broadcast"}
		v.source = sources[(slices.Index(sources, v.source)+1)%len(sources)]
		return m.loadUnifiedCalendar(false, "", now)
	case "/", "h", "i":
		field, value := "Search", v.query
		if msg.String() == "h" {
			field, value = "Host", v.host
		} else if msg.String() == "i" {
			field, value = "Station", v.station
		}
		v.form = &calendarForm{action: "filter", fields: []string{field}, values: []string{value}}
	case "r":
		if v.details && row.Kind == "youtube" {
			return m.loadUnifiedCalendar(true, ":youtube", now)
		}
		if v.details && row.Kind == "radio" {
			return m.loadUnifiedCalendar(true, row.Source, now)
		}
		return m.loadUnifiedCalendar(true, "", now)
	case "enter":
		if row.ID != "" {
			v.details = !v.details
		}
	case "p":
		if !v.loading {
			return m.playCalendarEntry(row)
		}
	case "n", "e", "a", "c", "H", "G":
		if !v.loading || msg.String() == "n" {
			return m.openCalendarBroadcastForm(msg.String(), row, now)
		}
	case "P":
		if !m.PlaySchedule.Enabled {
			return m.openScheduleLineup(now), nil
		}
		return m.updateShowCalendar("P")
	case "L", "R", "S", "X":
		return m.updateShowCalendar(msg.String())
	}
	return m, nil
}

func (m model) playCalendarEntry(row agendaEntry) (model, tea.Cmd) {
	v := m.ShowCalendar.Agenda
	if row.Cancelled || row.VideoStatus == "unavailable" {
		v.status = "This airing is unavailable."
		return m, nil
	}
	switch row.Kind {
	case "radio":
		if station, ok := radio.Find(row.Source); ok {
			next, started := m.loadStation(*station)
			if started {
				next.ShowCalendar.Open, next.ShowCalendar.Agenda = false, nil
				next.ShowGuide.Open, next.FollowedRadioShows.Open = false, false
				next = next.cancelActiveDJSet()
				next.ActiveIntent = radio.Intent{}
			}
			return next, nil
		}
		v.status = "Station is no longer in the catalog."
	case "youtube":
		if agendaVideoID.MatchString(row.ID) {
			return m, func() tea.Msg {
				return calendarActionResult{err: openInBrowser("https://www.youtube.com/watch?v=" + row.ID), status: "YouTube opened in the browser."}
			}
		}
	}
	return m, nil
}

func calendarOnAir(row agendaEntry, now time.Time) bool {
	if row.Cancelled {
		return false
	}
	if row.Kind == "youtube" && row.VideoStatus == "live" {
		return true
	}
	if row.Start.After(now) || !row.End.After(now) {
		return false
	}
	switch row.Kind {
	case "radio":
		return true
	case "broadcast":
		return row.BroadcastStatus == "sending"
	}
	return false
}

func calendarEntryStatus(row agendaEntry, now time.Time) string {
	switch {
	case row.Cancelled:
		return "cancelled"
	case calendarOnAir(row, now):
		return "on air"
	case row.Kind == "youtube":
		return row.VideoStatus
	case row.Kind == "broadcast":
		return row.BroadcastStatus
	case !row.End.After(now):
		return "ended"
	default:
		return "upcoming"
	}
}

func (m model) renderUnifiedCalendar(now time.Time) string {
	v := m.ShowCalendar.Agenda
	if v.form != nil {
		return m.renderCalendarForm()
	}
	if m.ShowCalendar.Lineup != nil {
		return m.renderScheduleLineup()
	}
	footer := "↑↓ show • enter details • p tune/open • d/w/m range • ←→ date • t today • s source • f followed • / search • i station • h host • r refresh • L lineup • R resume • n new broadcast • esc"
	if v.details && v.selected().ID != "" {
		return m.renderCalendarDetails(v.selected(), now)
	}
	source := v.source
	if source == "" {
		source = "all sources"
	}
	rows := []string{fmt.Sprintf("%s · %s · %s", v.date.Format("Mon Jan 2, 2006"), v.rangeName, source)}
	for _, f := range []struct{ label, value string }{{"search", v.query}, {"station", v.station}, {"host", v.host}} {
		if f.value != "" {
			rows = append(rows, f.label+" · "+ui.PlainLine(f.value))
		}
	}
	if v.followed {
		rows = append(rows, "Followed shows only")
	}
	if v.status != "" {
		rows = append(rows, ui.PlainLine(v.status))
	}
	if m.ShowCalendar.Status != "" {
		rows = append(rows, ui.PlainLine(m.ShowCalendar.Status))
	}
	if m.PlaySchedule.Enabled {
		line := "Play Schedule active · P pause · S skip · X stop"
		if m.PlaySchedule.Paused {
			line = "Play Schedule paused · P resume · X stop"
		} else if at, next, ok := nextScheduleSwitch(m.PlaySchedule, now); ok && next >= 0 {
			line += fmt.Sprintf(" · next %s %s", at.In(now.Location()).Format("15:04"), scheduleSlotLabel(m.PlaySchedule.Slots[next]))
		}
		rows = append(rows, line)
	}
	if count := len(v.rows); count == 0 {
		rows = append(rows, "No shows in this interval.")
	} else {
		if current := slices.IndexFunc(v.rows, func(row agendaEntry) bool { return calendarOnAir(row, now) }); current >= 0 {
			rows = append(rows, "On air · "+ui.PlainLine(v.rows[current].Title))
		}
		if next := slices.IndexFunc(v.rows, func(row agendaEntry) bool {
			return !row.Cancelled && row.VideoStatus != "unavailable" && row.VideoStatus != "ended" && row.Start.After(now)
		}); next >= 0 {
			rows = append(rows, "Next · "+v.rows[next].Start.In(now.Location()).Format("Mon 15:04")+" "+ui.PlainLine(v.rows[next].Title))
		}
		if v.rangeName == "month" && m.Width >= 40 && m.Height >= 22 {
			rows = append(rows, calendarMonthGrid(v.date, v.selected().Start, v.rows)...)
		}
		visible := m.visibleListRows(footer, len(rows))
		start := min(max(0, v.index-visible/2), max(0, count-visible))
		for index, row := range v.rows[start:min(count, start+visible)] {
			marker := "  "
			if start+index == v.index {
				marker = "▶ "
			}
			rows = append(rows, fmt.Sprintf("%s%s · %s · %s · %s", marker,
				row.Start.In(now.Location()).Format("Mon Jan 2 15:04"), row.Kind, ui.PlainLine(row.Title), calendarEntryStatus(row, now)))
		}
	}
	if v.unavailable > 0 && v.status == "" {
		rows = append(rows, fmt.Sprintf("%d schedules are missing from the cache. Press r to refresh.", v.unavailable))
	}
	return ui.RenderWrappedControls("SHOW CALENDAR", rows, m.Width, footer)
}

func calendarMonthGrid(date, selected time.Time, entries []agendaEntry) []string {
	first := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
	end := first.AddDate(0, 1, 0)
	rows := []string{" Sun Mon Tue Wed Thu Fri Sat"}
	for day := first.AddDate(0, 0, -int(first.Weekday())); day.Before(end); {
		var line strings.Builder
		for range 7 {
			label := "    "
			if !day.Before(first) && day.Before(end) {
				next := day.AddDate(0, 0, 1)
				event := slices.ContainsFunc(entries, func(row agendaEntry) bool { return row.Start.Before(next) && row.End.After(day) && !row.Cancelled })
				switch {
				case !selected.Before(day) && selected.Before(next):
					label = fmt.Sprintf("[%2d]", day.Day())
				case event:
					label = fmt.Sprintf(" %2d•", day.Day())
				default:
					label = fmt.Sprintf(" %2d ", day.Day())
				}
			}
			line.WriteString(label)
			day = day.AddDate(0, 0, 1)
		}
		rows = append(rows, line.String())
	}
	return rows
}

func (m model) renderCalendarDetails(row agendaEntry, now time.Time) string {
	rows := []string{
		fmt.Sprintf("%s–%s · %s", row.Start.In(now.Location()).Format("Mon Jan 2 15:04"), row.End.In(now.Location()).Format("15:04 MST"), calendarEntryStatus(row, now)),
		ui.PlainLine(row.Kind + " · " + row.Source),
	}
	for _, field := range []struct{ label, value string }{{"Host", row.Presenter}, {"Language", row.Language}, {"Topic", row.Topic}} {
		if field.value != "" {
			rows = append(rows, field.label+" · "+ui.PlainLine(field.value))
		}
	}
	if row.Followed {
		rows = append(rows, "Followed show")
	}
	if !row.CachedAt.IsZero() {
		rows = append(rows, "Publisher checked "+row.CachedAt.In(now.Location()).Format("Mon Jan 2 15:04"))
	}
	if !row.OriginalStart.IsZero() && !row.Start.Equal(row.OriginalStart) {
		rows = append(rows, "Moved from "+row.OriginalStart.In(now.Location()).Format("Mon Jan 2 15:04"))
	}
	if row.Description != "" {
		rows = append(rows, ui.PlainLine(row.Description))
	}
	if status := m.ShowCalendar.Agenda.status; status != "" {
		rows = append(rows, ui.PlainLine(status))
	}
	footer := "esc back"
	switch row.Kind {
	case "radio":
		footer = "p tune • r refresh station • L lineup • esc back"
	case "youtube":
		footer = "p open in browser • r refresh metadata • esc back"
	case "broadcast":
		footer = "e edit • a arm draft • c cancel armed occurrence • H rehearse • G live controls • esc back"
	}
	return ui.RenderWrappedControls(ui.PlainLine(row.Title), rows, m.Width, footer)
}
