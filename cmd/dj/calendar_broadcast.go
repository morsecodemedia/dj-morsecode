package main

import (
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type calendarForm struct {
	action         string
	fields, values []string
	index          int
	row            agendaEntry
}

func (m model) openCalendarBroadcastForm(key string, row agendaEntry, now time.Time) (model, tea.Cmd) {
	v := m.ShowCalendar.Agenda
	form := &calendarForm{row: row}
	if key == "n" {
		form.action = "broadcast-plan"
		form.fields = []string{"Draft name", "Start (RFC3339)", "Rundown JSON path"}
		form.values = []string{"", now.Add(time.Hour).Truncate(time.Minute).Format(time.RFC3339), ""}
		v.form = form
		return m, nil
	}
	if row.Kind != "broadcast" {
		return m, nil
	}
	path, err := appConfigPath(broadcastPlansFile)
	if err != nil {
		v.status = err.Error()
		return m, nil
	}
	plans, err := readOptionalJSON[map[string]broadcastPlan](path)
	if err != nil {
		v.status = err.Error()
		return m, nil
	}
	plan, hasPlan := plans[row.Source]
	switch {
	case key == "e" && row.BroadcastStatus == "draft":
		form.action = "broadcast-plan"
		form.fields = []string{"Start (RFC3339)", "Rundown JSON path"}
		form.values = []string{row.Start.Format(time.RFC3339), plan.Rundown}
	case key == "e" && row.BroadcastStatus == "scheduled":
		form.action = "move"
		form.fields = []string{"New start (RFC3339)"}
		form.values = []string{row.Start.Format(time.RFC3339)}
	case key == "c" && row.BroadcastStatus == "scheduled":
		form.action = "cancel"
		form.fields = []string{"Type yes to cancel this occurrence"}
		form.values = []string{""}
	case key == "a" && row.BroadcastStatus == "draft":
		form.action = "broadcast-arm"
		form.fields = []string{"Destination JSON path"}
		form.values = []string{""}
	case key == "H" && hasPlan:
		form.action = "broadcast-rehearse-live"
		form.fields = []string{"New output WAV path", "Rundown JSON path"}
		form.values = []string{"", plan.Rundown}
	case key == "G" && hasPlan:
		form.action = "broadcast-live"
		form.fields = []string{"Destination JSON path", "Microphone device", "Rundown JSON path"}
		form.values = []string{"", "", plan.Rundown}
	default:
		v.status = "That action is unavailable for this broadcast."
		return m, nil
	}
	v.form = form
	return m, nil
}

func (m model) updateCalendarForm(msg tea.KeyMsg, now time.Time) (model, tea.Cmd) {
	v := m.ShowCalendar.Agenda
	f := v.form
	switch msg.Type {
	case tea.KeyEsc:
		v.form = nil
	case tea.KeyTab, tea.KeyDown:
		f.index = (f.index + 1) % len(f.fields)
	case tea.KeyShiftTab, tea.KeyUp:
		f.index = (f.index + len(f.fields) - 1) % len(f.fields)
	case tea.KeyCtrlU:
		f.values[f.index] = ""
	case tea.KeyBackspace:
		runes := []rune(f.values[f.index])
		if len(runes) > 0 {
			f.values[f.index] = string(runes[:len(runes)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		value := f.values[f.index] + msg.String()
		if len(value) <= 4096 && !strings.ContainsFunc(value, unicode.IsControl) {
			f.values[f.index] = value
		}
	case tea.KeyEnter:
		v.form = nil
		if f.action == "filter" {
			value := strings.TrimSpace(f.values[0])
			switch f.fields[0] {
			case "Host":
				v.host = value
			case "Station":
				v.station = value
			default:
				v.query = value
			}
			return m.loadUnifiedCalendar(false, "", now)
		}
		if f.action == "move" || f.action == "cancel" {
			if f.action == "cancel" && !strings.EqualFold(strings.TrimSpace(f.values[0]), "yes") {
				return m, nil
			}
			err := editCalendarAiring(f.row, f.action, f.values[0], now)
			if err != nil {
				v.status = err.Error()
				return m, nil
			}
			return m.loadUnifiedCalendar(false, "", now)
		}
		return m.runCalendarBroadcast(f)
	}
	return m, nil
}

func (m model) runCalendarBroadcast(f *calendarForm) (model, tea.Cmd) {
	args := []string{f.action}
	switch f.action {
	case "broadcast-plan":
		if len(f.values) == 2 {
			args = append(args, f.row.Source)
		}
		args = append(args, f.values...)
	case "broadcast-arm":
		args = append(args, f.row.Source, f.values[0])
	case "broadcast-rehearse-live":
		args = append(args, f.values[0], "--rundown", f.values[1])
	case "broadcast-live":
		args = append(args, f.values[0], f.values[1], "--rundown", f.values[2])
	}
	executable, err := os.Executable()
	if err != nil {
		m.ShowCalendar.Agenda.status = "Could not locate the DJ MorseCode executable."
		return m, nil
	}
	return m, tea.ExecProcess(exec.Command(executable, args...), func(err error) tea.Msg {
		return calendarActionResult{err: err, reload: true}
	})
}

func editCalendarAiring(row agendaEntry, action, value string, now time.Time) error {
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		return err
	}
	id, ok := strings.CutPrefix(row.ID, "broadcast:")
	if !ok || row.BroadcastStatus != "scheduled" {
		return errStateChanged
	}
	before, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil {
		return err
	}
	prior, exists := before[id]
	if !exists || !prior.Start.Equal(row.Start) || !prior.End.Equal(row.End) || prior.Status != "scheduled" {
		return errStateChanged
	}
	next := prior
	if action == "move" {
		start, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
		if err != nil || !start.After(now) {
			return fmt.Errorf("enter a future start in RFC3339")
		}
		next.Start, next.End = start, start.Add(prior.End.Sub(prior.Start))
	} else {
		next.Status = "canceled"
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[map[string]broadcastAiring](path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(prior, current[id]) {
			return errStateChanged
		}
		newID := broadcastAiringKey(next)
		if newID != id {
			if target, exists := current[newID]; exists && target.Status != "rescheduled" {
				return fmt.Errorf("this airing already has a schedule record")
			}
			if _, exists := current[newID]; !exists && len(current) >= 5000 {
				return fmt.Errorf("broadcast airing limit reached")
			}
			for otherID, other := range current {
				if otherID != id && (other.Status == "scheduled" || other.Status == "sending") &&
					other.Start.Before(next.End) && next.Start.Before(other.End) {
					return fmt.Errorf("airing overlaps armed broadcast %q", other.Plan)
				}
			}
			prior.Status = "rescheduled"
			current[id] = prior
		}
		current[newID] = next
		return saveStateJSON(path, current)
	})
}

func (m model) renderCalendarForm() string {
	f := m.ShowCalendar.Agenda.form
	rows := make([]string, 0, len(f.fields))
	for i, field := range f.fields {
		marker := "  "
		if f.index == i {
			marker = "▶ "
		}
		rows = append(rows, marker+field+" · "+ui.PlainLine(f.values[i]))
	}
	title := "BROADCAST"
	if f.action == "filter" {
		title = "CALENDAR FILTER"
	} else if f.row.Title != "" {
		title += " · " + ui.PlainLine(f.row.Title)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, "tab field • ctrl+u clear • enter continue • esc back")
}
