package main

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type showAiring struct {
	Show    followedRadioShow
	Program radioProgram
	Cached  bool
}

type showCalendar struct {
	Agenda        *unifiedCalendar
	AgendaRequest uint64
	Lineup        *scheduleLineupReview
	Open          bool
	Index         int
	Entries       []showAiring
	LastFetch     time.Time
	Request       uint64
	Status        string
	Notice        string
	NoticeUntil   time.Time
	Notified      map[string]bool
	Settings      reminderSettings
}

type reminderSettings struct {
	QuietStart, QuietEnd string
}

type showCalendarResult struct {
	Request  uint64
	Entries  []showAiring
	Selected []showAiring
	Failures int
}

func showCalendarCommand(shows, selected []followedRadioShow, request uint64, now time.Time) tea.Cmd {
	// Capture station data on the UI goroutine before fetching publisher data.
	byURL := make(map[string][]followedRadioShow)
	for _, show := range slices.Concat(shows, selected) {
		if station, ok := radio.Find(show.StationID); ok {
			if address := guideScheduleURL(*station); address != "" {
				byURL[address] = append(byURL[address], show)
			}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		result := showCalendarResult{Request: request}
		end := now.Local().AddDate(0, 0, 7)
		overrides, overrideErr := readAgendaOverrides()
		if overrideErr != nil {
			result.Failures++
		}
		for _, address := range slices.Sorted(maps.Keys(byURL)) {
			schedule, err := fetchStationSchedule(ctx, address, true)
			if err != nil {
				result.Failures++
				continue
			}
			for _, program := range schedule.Programs {
				for _, show := range byURL[address] {
					if !showMatches(show, program) {
						continue
					}
					adjusted := program
					row := applyAgendaOverride(agendaEntry{ID: icalUID(followedRadioShow{StationID: show.StationID, ShowID: program.ShowID, Title: program.Title}, program), Kind: "radio",
						Start: program.Start, End: program.End, OriginalStart: program.OriginalStart, Cancelled: program.Cancelled}, overrides)
					adjusted.Start, adjusted.End, adjusted.Cancelled, adjusted.OriginalStart = row.Start, row.End, row.Cancelled, row.OriginalStart
					if adjusted.End.After(now) && adjusted.Start.Before(end) {
						airing := showAiring{show, adjusted, !schedule.CachedAt.IsZero()}
						if slices.Contains(shows, show) {
							result.Entries = append(result.Entries, airing)
						} else {
							result.Selected = append(result.Selected, airing)
						}
					}
				}
			}
		}
		slices.SortStableFunc(result.Entries, func(a, b showAiring) int {
			if n := a.Program.Start.Compare(b.Program.Start); n != 0 {
				return n
			}
			return cmp.Compare(a.Show.Title, b.Show.Title)
		})
		return result
	}
}

func (m model) openShowCalendar() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	m.ShowCalendar.Open = true
	now := time.Now()
	m.ShowCalendar.Agenda = &unifiedCalendar{date: now, rangeName: "week"}
	m, agenda := m.loadUnifiedCalendar(false, "", now)
	m, followed := m.refreshShowCalendar(now, false)
	return m, tea.Batch(agenda, followed)
}

func (m model) refreshShowCalendar(now time.Time, remindersOnly bool) (model, tea.Cmd) {
	view := &m.ShowCalendar
	view.LastFetch = now
	shows, err := readFollowedRadioShows()
	if err != nil {
		view.Status = err.Error()
		return m, nil
	}
	if remindersOnly && !m.PlaySchedule.Enabled && !slices.ContainsFunc(shows, func(show followedRadioShow) bool { return show.ReminderMinutes > 0 }) {
		return m, nil
	}
	if path, err := appConfigPath("show-reminders.json"); err == nil {
		view.Settings, _ = readOptionalJSON[reminderSettings](path)
	}
	view.Request++
	if view.Open {
		view.Status = "Loading the next seven days…"
	}
	var selected []followedRadioShow
	if m.PlaySchedule.Enabled {
		for i, slot := range m.PlaySchedule.Slots {
			if slot.StationID == "" || m.PlaySchedule.Skipped[i] || !slot.End.After(now) {
				continue
			}
			show := followedRadioShow{StationID: slot.StationID, ShowID: slot.ShowID, Title: slot.Title}
			matches := func(candidate followedRadioShow) bool {
				return candidate.StationID == slot.StationID &&
					sameScheduledShow(slot, radioProgram{ShowID: candidate.ShowID, Title: candidate.Title})
			}
			if !slices.ContainsFunc(shows, matches) && !slices.ContainsFunc(selected, matches) {
				selected = append(selected, show)
			}
		}
	}
	return m, showCalendarCommand(shows, selected, view.Request, now)
}

func (m model) receiveShowCalendar(msg showCalendarResult) model {
	view := &m.ShowCalendar
	if msg.Request != view.Request {
		return m
	}
	view.Entries = msg.Entries
	view.Index = min(view.Index, max(0, len(view.Entries)-1))
	view.Status = ""
	if msg.Failures > 0 {
		view.Status = fmt.Sprintf("%d publisher schedules unavailable.", msg.Failures)
	}
	var changed string
	m.PlaySchedule, changed = reconcilePlaySchedule(m.PlaySchedule, slices.Concat(msg.Entries, msg.Selected), time.Now())
	if changed != "" {
		m.ShowCalendar.Status = appendPlaybackStatus(m.ShowCalendar.Status, changed)
		m = m.updateScheduleResume()
	}
	return m
}

func (m model) updateShowCalendar(key string) (tea.Model, tea.Cmd) {
	view := &m.ShowCalendar
	if view.Lineup != nil {
		return m.updateScheduleLineup(key, time.Now())
	}
	switch key {
	case "esc":
		view.Open = false
	case "up", "k":
		view.Index = max(0, view.Index-1)
	case "down", "j":
		view.Index = min(view.Index+1, max(0, len(view.Entries)-1))
	case "r":
		return m.refreshShowCalendar(time.Now(), false)
	case "L":
		m = m.openScheduleLineup(time.Now())
	case "R":
		if !m.PlaySchedule.Enabled {
			m = m.reopenScheduleFromCheckpoint(time.Now())
		}
	case "P":
		if !m.PlaySchedule.Enabled {
			m = m.startPlaySchedule(time.Now())
		} else {
			m.PlaySchedule.Paused = !m.PlaySchedule.Paused
			if m.PlaySchedule.Paused {
				m.ShowCalendar.Status = "Play Schedule paused."
			} else {
				m.ShowCalendar.Status = "Play Schedule resumed."
			}
		}
	case "S":
		if current := m.PlaySchedule.Current; m.PlaySchedule.Enabled && current >= 0 {
			m = m.skipPlayScheduleSlot(current)
			m = m.finishBlindStation()
			m.ShowCalendar.Status = "Skipped this Play Schedule slot."
		}
	case "X":
		if m.PlaySchedule.Enabled {
			m = m.finishBlindStation()
			m.PlaySchedule.Enabled = false
			m = m.updateScheduleResume()
			m.PlaySchedule = playScheduleState{}
			m.ShowCalendar.Status = "Play Schedule stopped."
		}
	case "enter":
		if len(view.Entries) == 0 {
			return m, nil
		}
		if station, ok := radio.Find(view.Entries[view.Index].Show.StationID); ok {
			next, started := m.loadStation(*station)
			if started {
				next.ShowCalendar.Open = false
				next.FollowedRadioShows.Open = false
				next.ShowGuide.Open = false
				next = next.cancelActiveDJSet()
				next.ActiveIntent = radio.Intent{}
			}
			return next, nil
		}
	}
	return m, nil
}

func (m model) renderShowCalendar() string {
	view := m.ShowCalendar
	if view.Lineup != nil {
		return m.renderScheduleLineup()
	}
	const footer = "↑↓ airing • ↵ tune • r refresh • L lineup • R resume lineup • P play/pause • S skip slot • X stop schedule • esc"
	var rows []string
	if view.Status != "" {
		rows = append(rows, view.Status)
	}
	if m.PlaySchedule.Enabled && !m.PlaySchedule.Paused {
		if at, index, ok := nextScheduleSwitch(m.PlaySchedule, time.Now()); ok {
			label := "No following slot"
			if index >= 0 {
				label = scheduleSlotLabel(m.PlaySchedule.Slots[index])
			}
			rows = append(rows, fmt.Sprintf("Next switch %s · %s", at.Local().Format("15:04"), label))
		}
	}
	if len(view.Entries) == 0 {
		rows = append(rows, "No upcoming airings for followed shows.")
	}
	count := m.visibleListRows(footer, len(rows))
	start := min(max(0, view.Index-count/2), max(0, len(view.Entries)-count))
	for i, entry := range view.Entries[start:min(start+count, len(view.Entries))] {
		line := fmt.Sprintf("%s · %s", entry.Program.Start.Local().Format("Mon Jan 2 15:04"), entry.Show.Title)
		if station, ok := radio.Find(entry.Show.StationID); ok {
			line += " · " + station.Name
		}
		if entry.Cached {
			line += " · cached"
		}
		if start+i == view.Index {
			line = "▶ " + line
		}
		rows = append(rows, line)
	}
	return ui.RenderWrappedControls("FOLLOWED SHOW CALENDAR", rows, m.Width, footer)
}

func (r reminderSettings) quietAt(now time.Time) bool {
	start, err := time.Parse("15:04", r.QuietStart)
	end, e2 := time.Parse("15:04", r.QuietEnd)
	if err != nil || e2 != nil || start.Equal(end) {
		return false
	}
	current := now.Local().Format("15:04")
	return r.QuietStart < r.QuietEnd && current >= r.QuietStart && current < r.QuietEnd ||
		r.QuietStart > r.QuietEnd && (current >= r.QuietStart || current < r.QuietEnd)
}

func (m model) showReminders(now time.Time) (model, tea.Cmd) {
	view := &m.ShowCalendar
	if !view.Settings.quietAt(now) {
		for _, entry := range view.Entries {
			if entry.Show.ReminderMinutes <= 0 || entry.Program.Cancelled || entry.Cached || now.After(entry.Program.Start) ||
				now.Before(entry.Program.Start.Add(-time.Duration(entry.Show.ReminderMinutes)*time.Minute)) {
				continue
			}
			id := icalUID(entry.Show, entry.Program)
			if view.Notified[id] {
				continue
			}
			if view.Notified == nil || len(view.Notified) > 1024 {
				view.Notified = make(map[string]bool)
			}
			view.Notified[id] = true
			view.Notice = fmt.Sprintf("%s starts at %s", entry.Show.Title, entry.Program.Start.Local().Format("15:04"))
			view.NoticeUntil = now.Add(18 * time.Second)
			break
		}
	}
	period := 30 * time.Minute
	if m.PlaySchedule.Enabled {
		period = 5 * time.Minute
	}
	if now.Sub(view.LastFetch) >= period {
		return m.refreshShowCalendar(now, true)
	}
	return m, nil
}
