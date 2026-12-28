package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestICalEscape(t *testing.T) {
	got := icalEscape("A, B; C\\D\nE")
	if got != `A\, B\; C\\D\nE` {
		t.Fatalf("icalEscape = %q", got)
	}
}

func TestICalUIDStableAndTimeZoneIndependent(t *testing.T) {
	show := followedRadioShow{StationID: "fixture", ShowID: "show-1", Title: "Morning"}
	start := time.Date(2026, 12, 27, 9, 0, 0, 0, time.FixedZone("publisher", -5*60*60))
	a := icalUID(show, radioProgram{Start: start})
	b := icalUID(show, radioProgram{Start: start.UTC()})
	if a == "" || a != b {
		t.Fatalf("UIDs differ for same instant: %q %q", a, b)
	}
	if a == icalUID(show, radioProgram{Start: start.Add(time.Minute)}) {
		t.Fatal("distinct airing reused UID")
	}
}

func TestWriteFollowedShowsICalendarWithPublisherMetadata(t *testing.T) {
	old := radio.Stations
	const address = "https://example.org/schedule.json"
	radio.Stations = append(slices.Clone(old), radio.Station{ID: "ical-fixture", Name: "Fixture", ScheduleURL: address})
	t.Cleanup(func() { radio.Stations = old })
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	fetch := func(_ context.Context, url string, week ...bool) (stationSchedule, error) {
		if url != address || len(week) != 1 || !week[0] {
			t.Fatalf("unexpected lookup %q %v", url, week)
		}
		return stationSchedule{Programs: []radioProgram{{Title: "Night show", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Description: "Publisher description"}}}, nil
	}
	var output strings.Builder
	if err := writeFollowedShowsICalendarWith(context.Background(), &output, []followedRadioShow{{StationID: "ical-fixture", Title: "Night show"}}, now, fetch); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "BEGIN:VEVENT\r\n", "SUMMARY:Night show\r\n", "DTSTART:", "Z\r\nDTEND:", "END:VCALENDAR\r\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("calendar missing %q: %s", want, text)
		}
	}
}
