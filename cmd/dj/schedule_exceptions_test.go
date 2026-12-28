package main

import (
	"testing"
	"time"
)

func TestApplyScheduleExceptionsScopesStationAndLocalDate(t *testing.T) {
	path, err := appConfigPath("schedule-exceptions.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err = appConfigPath("schedule-exceptions.json")
	if err != nil {
		t.Fatal(err)
	}
	program := radioProgram{Title: "Morning Show", ShowID: "m", Start: time.Date(2026, 12, 27, 15, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 27, 16, 0, 0, 0, time.UTC)}
	config := scheduleExceptions{Entries: []scheduleException{{StationURL: "https://station.example/schedule", Date: "2026-12-27", ShowID: "m", Action: "replace", Replacement: &radioProgram{Title: "Special", ShowID: "special"}}}}
	if err := saveStateJSON(path, config); err != nil {
		t.Fatal(err)
	}
	schedule := stationSchedule{TimeZone: "America/New_York", Programs: []radioProgram{program}}
	got := applyScheduleExceptions("https://station.example/schedule", schedule, time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC))
	if len(got.Programs) != 1 || got.Programs[0].Title != "Special" || !got.Programs[0].Start.Equal(program.Start) {
		t.Fatalf("replacement not applied: %#v", got.Programs)
	}
	other := applyScheduleExceptions("https://other.example/schedule", schedule, time.Now())
	if len(other.Programs) != 1 || other.Programs[0].Title != program.Title {
		t.Fatalf("exception leaked across stations: %#v", other.Programs)
	}
}
