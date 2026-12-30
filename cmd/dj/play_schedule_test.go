package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlaySchedulePrefersShowAndReturnsToBlindBlock(t *testing.T) {
	start := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	slots := []scheduledListen{
		{Start: start, End: start.Add(2 * time.Hour), Blind: &scheduleBlindBlock{}},
		{Start: start.Add(time.Hour), End: start.Add(90 * time.Minute), StationID: "show"},
		{Start: start.Add(65 * time.Minute), End: start.Add(75 * time.Minute), Set: &savedDJSet{}},
	}
	for _, step := range []struct {
		offset        time.Duration
		current, want int
		skipped       map[int]bool
	}{
		{0, -1, 0, nil},
		{time.Hour, 0, 1, nil},
		{65 * time.Minute, 1, 2, nil},
		{70 * time.Minute, 2, 2, nil},
		{70 * time.Minute, 1, 1, nil},
		{65 * time.Minute, 1, 1, map[int]bool{2: true}},
		{90 * time.Minute, 1, 0, nil},
		{2 * time.Hour, 0, -1, nil},
	} {
		if got := selectScheduleSlot(slots, step.skipped, step.current, start.Add(step.offset), scheduleTransitionPolicy{}); got != step.want {
			t.Fatalf("at %s: got %d, want %d", step.offset, got, step.want)
		}
	}
}

func TestBroadcastDraftAppearsInAgendaAndRejectsConflicts(t *testing.T) {
	setStationImportConfig(t)
	file := filepath.Join(t.TempDir(), "rundown.json")
	if err := os.WriteFile(file, []byte(`{"Name":"Fixture show","SlotSeconds":1800,"Segments":[{"Kind":"live","Title":"Fixture host","Seconds":1800}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := saveBroadcastPlan([]string{"one", "2026-12-28T19:00:00Z", file}, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatal(err)
	}
	if err := saveBroadcastPlan([]string{"two", "2026-12-28T19:29:00Z", file}, strings.NewReader("yes\n"), &out); err == nil {
		t.Fatal("accepted an overlapping broadcast")
	}
	out.Reset()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	if err := renderShowAgenda([]string{"2026-12-28", "day", "broadcast"}, &out, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "19:00 UTC–19:30 UTC") || !strings.Contains(out.String(), "Fixture show") ||
		!strings.Contains(out.String(), "draft") || strings.Contains(out.String(), file) {
		t.Fatalf("unexpected agenda: %s", &out)
	}
}

func TestFollowedCalendarPlayScheduleControls(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now()
	m := model{ShowCalendar: showCalendar{
		Open: true,
		Entries: []showAiring{{
			Show:    followedRadioShow{StationID: "fixture", Title: "Fixture show"},
			Program: radioProgram{Title: "Fixture show", Start: now.Add(-time.Minute), End: now.Add(time.Minute)},
		}},
	}}
	next, _ := m.updateShowCalendar("P")
	m = next.(model)
	if !m.PlaySchedule.Enabled || m.PlaySchedule.Paused || len(m.PlaySchedule.Slots) != 1 ||
		m.PlaySchedule.Slots[0].StationID != "fixture" {
		t.Fatalf("play control did not load followed airing: %+v", m.PlaySchedule)
	}
	next, _ = m.updateShowCalendar("P")
	m = next.(model)
	if !m.PlaySchedule.Paused {
		t.Fatal("play control did not pause automation")
	}
	next, _ = m.updateShowCalendar("X")
	if next.(model).PlaySchedule.Enabled {
		t.Fatal("stop control did not clear automation")
	}
}

func TestScheduleLineupCanExcludeUpcomingSlots(t *testing.T) {
	setStationImportConfig(t)
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
	m := model{ShowCalendar: showCalendar{
		Open: true,
		Entries: []showAiring{
			{Show: followedRadioShow{StationID: "first"}, Program: radioProgram{Title: "First", Start: now.Add(time.Hour), End: now.Add(3 * time.Hour)}},
			{Show: followedRadioShow{StationID: "second"}, Program: radioProgram{Title: "Second", Start: now.Add(2 * time.Hour), End: now.Add(4 * time.Hour)}},
		},
	}}
	m = m.openScheduleLineup(now)
	if m.ShowCalendar.Lineup == nil {
		t.Fatal("schedule lineup did not open")
	}
	next, _ := m.updateScheduleLineup(" ", now)
	next, _ = next.(model).updateScheduleLineup("enter", now)
	m = next.(model)
	if !m.PlaySchedule.Enabled || !m.PlaySchedule.Skipped[0] || m.PlaySchedule.Skipped[1] || m.ShowCalendar.Lineup != nil {
		t.Fatalf("unexpected selected schedule: %+v", m.PlaySchedule)
	}
	if at, i, ok := nextScheduleSwitch(m.PlaySchedule, now); !ok || i != 1 || !at.Equal(now.Add(2*time.Hour)) {
		t.Fatalf("next switch did not respect selection: %v, %d, %t", at, i, ok)
	}
}

func TestScheduleResumeUsesOnlyStillMatchingSelectedSlots(t *testing.T) {
	setStationImportConfig(t)
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
	path, err := appConfigPath("play-schedule.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, scheduleTransitionPolicy{OfferResume: true, Overlap: "earliest"}); err != nil {
		t.Fatal(err)
	}
	first := showAiring{Show: followedRadioShow{StationID: "first"}, Program: radioProgram{Title: "First", Start: now.Add(time.Hour), End: now.Add(3 * time.Hour)}}
	second := showAiring{Show: followedRadioShow{StationID: "second"}, Program: radioProgram{Title: "Second", Start: now.Add(2 * time.Hour), End: now.Add(4 * time.Hour)}}
	m := model{ShowCalendar: showCalendar{Entries: []showAiring{first, second}}}
	m = m.startPlaySchedule(now)
	if !m.PlaySchedule.Enabled {
		t.Fatal(m.ShowCalendar.Status)
	}
	third := second
	third.Show.StationID, third.Program.Title = "third", "Newly added"
	second.Program.Start = second.Program.Start.Add(15 * time.Minute)
	resumed := (model{ShowCalendar: showCalendar{Entries: []showAiring{first, second, third}}}).reopenScheduleFromCheckpoint(now)
	review := resumed.ShowCalendar.Lineup
	if resumed.PlaySchedule.Enabled || review == nil || !review.Plan.Skipped[1] || !review.Plan.Skipped[2] || review.Plan.Skipped[0] {
		t.Fatalf("unexpected resumed lineup: %+v", review)
	}
	plan := m.PlaySchedule
	if got := selectScheduleSlot(plan.Slots, nil, -1, now.Add(150*time.Minute), plan.Policy); got != 0 {
		t.Fatalf("earliest overlap policy selected slot %d", got)
	}
	if got := selectScheduleSlot(plan.Slots, nil, -1, now.Add(150*time.Minute), scheduleTransitionPolicy{}); got != 1 {
		t.Fatalf("latest overlap policy selected slot %d", got)
	}
}
