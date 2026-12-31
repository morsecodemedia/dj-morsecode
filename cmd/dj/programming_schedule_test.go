package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestScheduledSetMatchesLocalDayAndAvoidsPastOccurrences(t *testing.T) {
	now := time.Date(2026, time.December, 24, 15, 0, 0, 0, time.FixedZone("EST", -5*3600))
	rule := djScheduleRule{Days: []string{"Thu"}, At: "14:55", Set: "After hours"}
	got, ok := nextDJOccurrence(rule, now)
	want := time.Date(2026, time.December, 31, 14, 55, 0, 0, now.Location())
	if !ok || !got.Equal(want) {
		t.Fatalf("next schedule = %v %v, want %v", got, ok, want)
	}
}

func TestKUTXScheduleAcrossMidnight(t *testing.T) {
	var data strings.Builder
	for i := range 7 {
		fmt.Fprintf(&data, `<ul class="kutx-weekday-container" id="kutx-%s"><li class="kutx-schedule-list-item"><span class="kutx-schedule-list-time">11:00 pm - 1:00 am</span><span class="kutx-schedule-list-title">Night show</span><a class="kutx-schedule-list-host">Fixture Host</a></li></ul>`, strings.ToLower(time.Weekday(i).String()))
	}
	now := time.Date(2026, time.December, 24, 17, 0, 0, 0, time.UTC)
	parsed, err := parseKUTXSchedule([]byte(data.String()), now, 7)
	if err != nil || len(parsed.Programs) < 7 {
		t.Fatalf("parsed %d schedule entries: %v", len(parsed.Programs), err)
	}
	for _, program := range parsed.Programs {
		if program.End.Sub(program.Start) != 2*time.Hour || program.End.Day() == program.Start.Day() {
			t.Fatalf("bad overnight program time: %+v", program)
		}
		if program.Presenter != "Fixture Host" {
			t.Fatalf("publisher host was not mapped: %+v", program)
		}
	}
}

func TestLiveKUTXSchedule(t *testing.T) {
	if os.Getenv("DJ_TEST_KUTX_SCHEDULE") != "1" {
		t.Skip("set DJ_TEST_KUTX_SCHEDULE=1 to check the publisher's schedule page")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	schedule, err := readKUTXSchedule(ctx, time.Now(), true)
	if err != nil || len(schedule.Programs) < 7 {
		t.Fatalf("publisher returned %d airings: %v", len(schedule.Programs), err)
	}
	t.Logf("parsed %d airings in %s", len(schedule.Programs), schedule.TimeZone)
}

func TestMixedSetCheckpointKeepsCurrentItemAndPositionAfterReopen(t *testing.T) {
	setStationImportConfig(t)
	path, _, err := openDJSetProgress()
	if err != nil {
		t.Fatal(err)
	}
	progress := djSetProgress{
		VibeID: radio.Presets[0].ID, Name: "Local then radio", Duration: setDurations[0],
		Elapsed: 5 * time.Minute, Stages: [3]int{2, 3, 2},
		Custom: [3]djSetStage{{Minutes: 10, MinEnergy: 2, MaxEnergy: 2, Queue: "Local", QueueKind: "queue"}},
		Mixed: mixedSetStage{
			Active: true, Current: roadmapMedia("current.wav"), Position: 32 * time.Second,
			Remaining: []source.MediaItem{roadmapMedia("next.wav")},
		},
	}
	if err := saveStateJSON(path, progress); err != nil {
		t.Fatal(err)
	}
	_, reloaded, err := openDJSetProgress()
	if err != nil || reloaded.Mixed.Current != progress.Mixed.Current || reloaded.Mixed.Position != progress.Mixed.Position ||
		!slices.Equal(reloaded.Mixed.Remaining, progress.Mixed.Remaining) {
		t.Fatalf("reopened checkpoint %+v: %v", reloaded.Mixed, err)
	}
}
