package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type djScheduleRule struct {
	Days         []string
	At           string
	Set, Profile string
	AutoStart    bool
	Once         time.Time   `json:",omitzero"`
	Skipped      []time.Time `json:",omitempty"`
}

type djScheduleView struct {
	Open        bool
	Offset      int
	Rows        []string
	Checked     string
	LastChecked time.Time
}

func nextDJOccurrence(rule djScheduleRule, now time.Time) (time.Time, bool) {
	if !rule.Once.IsZero() {
		return rule.Once.In(now.Location()), !rule.Once.Before(now)
	}
	clock, err := time.Parse("15:04", rule.At)
	if err != nil || len(rule.Days) == 0 || (rule.Set == "") == (rule.Profile == "") {
		return time.Time{}, false
	}
	for offset := 0; offset <= 14; offset++ {
		day := now.AddDate(0, 0, offset)
		allowed := slices.ContainsFunc(rule.Days, func(name string) bool {
			weekday, valid := scheduleWeekday(name)
			return valid && weekday == day.Weekday()
		})
		if !allowed {
			continue
		}
		next := time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
		// Skip a local clock time that did not exist on the DST transition.
		if next.Format("15:04") == rule.At && !next.Before(now) && !slices.ContainsFunc(rule.Skipped, func(at time.Time) bool { return at.Equal(next) }) {
			return next, true
		}
	}
	return time.Time{}, false
}

func readDJSchedule() ([]djScheduleRule, error) {
	path, err := appConfigPath("dj-schedule.json")
	if err != nil {
		return nil, err
	}
	return readOptionalJSON[[]djScheduleRule](path)
}

func (m model) openDJSchedule() model {
	now := time.Now().Local()
	m.DJSchedule.Open = true
	m.DJSchedule.Offset = 0
	m.DJSchedule.Rows = nil
	rules, err := readDJSchedule()
	if err != nil {
		m.DJSchedule.Rows = []string{err.Error()}
		return m
	}
	type occurrence struct {
		At   time.Time
		Rule djScheduleRule
	}
	var list []occurrence
	for _, rule := range rules {
		if at, ok := nextDJOccurrence(rule, now); ok {
			list = append(list, occurrence{at, rule})
		}
	}
	slices.SortStableFunc(list, func(a, b occurrence) int { return a.At.Compare(b.At) })
	for _, entry := range list {
		rule := entry.Rule
		label := "Set · " + rule.Set
		if rule.Profile != "" {
			label = "Profile · " + rule.Profile
		}
		if rule.AutoStart {
			label += " · auto"
		}
		m.DJSchedule.Rows = append(m.DJSchedule.Rows, entry.At.Format("Mon Jan 2 15:04")+" · "+label)
	}
	if len(list) == 0 {
		m.DJSchedule.Rows = []string{"Add schedule entries to dj-schedule.json."}
	}
	return m
}

func (m model) updateDJSchedule(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.DJSchedule.Open = false
	case "r":
		m = m.openDJSchedule()
	case "up", "k":
		m.DJSchedule.Offset = max(0, m.DJSchedule.Offset-1)
	case "down", "j":
		m.DJSchedule.Offset = min(m.DJSchedule.Offset+1, max(0, len(m.DJSchedule.Rows)-1))
	}
	return m, nil
}

func (m model) renderDJSchedule() string {
	view := m.DJSchedule
	return ui.RenderWrappedControls("DJ SCHEDULE", view.Rows[view.Offset:min(len(view.Rows), view.Offset+m.infoListRows())], m.Width, "↑↓ scroll • r reload • esc")
}

func (m model) tickDJSchedule(now time.Time) model {
	now = now.Local().Truncate(time.Minute)
	key := now.Format("2006-01-02 15:04")
	if m.DJSchedule.Checked == key || m.Player == nil {
		return m
	}
	previous := m.DJSchedule.LastChecked
	m.DJSchedule.Checked, m.DJSchedule.LastChecked = key, now
	busy := !m.homeActive() || m.DJSet.active() || m.Palette.Open || m.SleepTimer.Open ||
		m.PlayingEntryID != 0 || m.PendingEntryID != 0
	rules, err := readDJSchedule()
	if err != nil {
		return m
	}
	if rule, at, ok := missedScheduledStart(rules, previous, now, busy); ok {
		name := rule.Set
		if name == "" {
			name = rule.Profile
		}
		m.PlaybackStatus = fmt.Sprintf("Missed scheduled start %q at %s.", name, at.Format("15:04"))
	}
	if busy {
		return m
	}
	for _, rule := range rules {
		at, ok := nextDJOccurrence(rule, now)
		if !rule.AutoStart || !ok || !at.Equal(now) {
			continue
		}
		if rule.Set != "" {
			dir, err := djSetFolder()
			if err != nil {
				break
			}
			sets, err := readSavedDJSets(dir)
			if err != nil {
				break
			}
			for _, set := range sets {
				if !strings.EqualFold(set.Name, rule.Set) {
					continue
				}
				return m.startClaimedDJSchedule(now, func(m model) model { return m.startScheduledVibe(set) })
			}
		} else {
			path, err := listeningProfilesPath()
			if err != nil {
				break
			}
			profiles, err := readOptionalJSON[[]listeningProfile](path)
			if err != nil {
				break
			}
			for _, profile := range profiles {
				if strings.EqualFold(profile.Name, rule.Profile) {
					return m.startClaimedDJSchedule(now, func(m model) model { return m.applyListeningProfile(profile) })
				}
			}
		}
		m.PlaybackStatus = fmt.Sprintf("Could not start the scheduled set or profile at %s.", rule.At)
		break
	}
	return m
}
