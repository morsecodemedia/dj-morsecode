package main

import (
	"fmt"
	"io"
	"slices"
	"time"
)

const calibrationDriftToleranceMS = 1000

func reportCalibrationDrift(key string, current endpointCorrection, out io.Writer) error {
	path, err := appConfigPath(radioCalibrationHistoryFile)
	if err != nil {
		return err
	}
	history, err := readOptionalJSON[map[string][]endpointCalibrationEdit](path)
	if err != nil {
		return err
	}
	return writeCalibrationDrift(history[key], current, time.Now(), out)
}

func writeCalibrationDrift(edits []endpointCalibrationEdit, current endpointCorrection, now time.Time, out io.Writer) error {
	// One reviewed multi-mark session per UTC day limits the influence of
	// repeated reviews of the same capture window.
	days := make(map[string]endpointCalibrationEdit)
	for _, edit := range edits {
		if edit.At.Before(now.AddDate(0, 0, -30)) || edit.At.After(now) || edit.Marks < 3 ||
			edit.Spread < 0 || edit.Spread > calibrationDriftToleranceMS || !edit.After.Present ||
			edit.After.Milliseconds < -maxRadioLyricOffsetMS || edit.After.Milliseconds > maxRadioLyricOffsetMS {
			continue
		}
		day := edit.At.UTC().Format(time.DateOnly)
		if edit.At.After(days[day].At) {
			days[day] = edit
		}
	}
	corrections := make([]int64, 0, len(days))
	for _, edit := range days {
		corrections = append(corrections, edit.After.Milliseconds)
	}
	if len(corrections) < 3 {
		_, err := fmt.Fprintf(out, "%d eligible review days in the last 30 days. At least three are needed to estimate drift.\n", len(corrections))
		return err
	}
	slices.Sort(corrections)
	median := (corrections[(len(corrections)-1)/2] + corrections[len(corrections)/2]) / 2
	spread := corrections[len(corrections)-1] - corrections[0]
	fmt.Fprintf(out, "%d review days · median %+d ms · between-day spread %d ms\n", len(corrections), median, spread)
	switch {
	case spread > calibrationDriftToleranceMS:
		_, err := fmt.Fprintln(out, "Corrections vary too much to suggest a change.")
		return err
	case !current.Present || median-current.Milliseconds >= calibrationDriftToleranceMS || current.Milliseconds-median >= calibrationDriftToleranceMS:
		_, err := fmt.Fprintf(out, "Consistent evidence. Preview %+d ms with radio-lyric-calibrate preview before deciding whether to apply it.\n", median)
		return err
	default:
		_, err := fmt.Fprintf(out, "The effective correction of %+d ms agrees with the review history.\n", current.Milliseconds)
		return err
	}
}
