package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestWWOZDatedWeeklySchedule(t *testing.T) {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 1, 5, 0, 0, 0, 0, loc)
	var fixture strings.Builder
	fixture.WriteString(`<div id="schedule-week"><ul>`)
	for i := range 7 {
		day := monday.AddDate(0, 0, i)
		date := day.Format("Monday Jan 2") + "th, 2026"
		fmt.Fprintf(&fixture, `<li class="list-group-item cull">
			<a data-bind="title-link" href="/programs/night/">Fixture Night</a>
			<div data-bind="formatted-date">%s</div>
			<span data-bind="start-time">11:00 pm</span><span data-bind="finish-time">1:00 am</span>
		</li>`, date)
	}
	fixture.WriteString(`</ul></div>`)
	now := monday.AddDate(0, 0, 2).Add(30 * time.Minute)
	daily, err := parseWWOZSchedule([]byte(fixture.String()), now, false)
	if err != nil || len(daily.Programs) != 3 {
		t.Fatalf("daily schedule length %d: %v", len(daily.Programs), err)
	}
	overnight := daily.Programs[0]
	if overnight.ShowID != "/programs/night" || overnight.Start.Day() != 6 ||
		overnight.End.Day() != 7 || overnight.End.Sub(overnight.Start) != 2*time.Hour {
		t.Fatalf("incorrect overnight airing: %+v", overnight)
	}
	weekly, err := parseWWOZSchedule([]byte(fixture.String()), now, true)
	if err != nil || len(weekly.Programs) != 7 {
		t.Fatalf("weekly schedule length %d: %v", len(weekly.Programs), err)
	}
	if _, err := parseWWOZSchedule([]byte(fixture.String()), now.AddDate(0, 0, 7), true); err == nil {
		t.Fatal("stale WWOZ week accepted")
	}
	if got := guideScheduleURL(radio.Station{Homepage: "https://wwoz.org/listen"}); got != wwozScheduleURL {
		t.Fatalf("WWOZ schedule route = %q", got)
	}
}

func TestLiveWWOZSchedule(t *testing.T) {
	if os.Getenv("DJ_TEST_WWOZ_SCHEDULE") != "1" {
		t.Skip("set DJ_TEST_WWOZ_SCHEDULE=1 to check the publisher's schedule page")
	}
	schedule, err := readWWOZSchedule(t.Context(), time.Now(), true)
	if err != nil || len(schedule.Programs) < 7 {
		t.Fatalf("publisher returned %d airings: %v", len(schedule.Programs), err)
	}
	t.Logf("parsed %d WWOZ airings in %s", len(schedule.Programs), schedule.TimeZone)
}
