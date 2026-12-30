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
		if got := activeScheduleSlot(slots, step.skipped, step.current, start.Add(step.offset)); got != step.want {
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
