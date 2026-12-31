package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func scheduledStationEvidence(station radio.Station) []stationEvidence {
	address := guideScheduleURL(station)
	if address == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), stationProbeTimeout)
	defer cancel()
	schedule, err := fetchStationSchedule(ctx, address)
	if err != nil || !schedule.CachedAt.IsZero() {
		return nil
	}
	var evidence []stationEvidence
	for _, program := range schedule.Programs[:min(8, len(schedule.Programs))] {
		if text := cleanStationName(program.Title + " " + program.Description); !program.Cancelled && text != "" {
			evidence = append(evidence, stationEvidence{"Publisher schedule", text})
		}
	}
	return evidence
}

func printStationRecordingEvidence(out io.Writer, id string, listens []observation.RadioTrackListen, now time.Time) {
	for _, row := range qualifiedStationRecordingRows(id, listens, now) {
		fmt.Fprintln(out, row)
	}
}

func qualifiedStationRecordingRows(id string, listens []observation.RadioTrackListen, now time.Time) []string {
	byRecording := make(map[string]observation.RadioTrackListen)
	for _, listen := range listens {
		if listen.StationID == id && listen.RecordingID != "" && !listen.PlayedAt.Before(now.AddDate(0, -3, 0)) &&
			!listen.PlayedAt.After(now) && listen.PlayedAt.After(byRecording[listen.RecordingID].PlayedAt) {
			byRecording[listen.RecordingID] = listen
		}
	}
	rows := make([]observation.RadioTrackListen, 0, len(byRecording))
	for _, listen := range byRecording {
		rows = append(rows, listen)
	}
	slices.SortFunc(rows, func(a, b observation.RadioTrackListen) int {
		if cmp := b.PlayedAt.Compare(a.PlayedAt); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.RecordingID, b.RecordingID)
	})
	var evidence []string
	for _, listen := range rows[:min(len(rows), 8)] {
		evidence = append(evidence, fmt.Sprintf("Qualified recording evidence · %s · %q / %q · %q",
			listen.PlayedAt.Format(time.DateOnly), listen.Artist, listen.Title, listen.RecordingID))
	}
	return evidence
}

func stampStationEvidence(fields map[string][]radio.FieldEvidence, now time.Time) {
	for field, entries := range fields {
		for i := range entries {
			item := &entries[i]
			if item.ObservedOn != "" {
				continue
			}
			item.ObservedOn = now.UTC().Format(time.DateOnly)
			if field == "name" {
				item.Reason = "The source supplies a candidate station name."
			} else {
				item.Reason = "The source supports this catalog term."
			}
		}
	}
}

func describeStationFieldEvidence(detail radio.FieldEvidence) string {
	return fmt.Sprintf("%q · %s · %s · %s · %q", detail.Value, detail.Source, detail.ObservedOn, detail.Reason, detail.Text)
}
