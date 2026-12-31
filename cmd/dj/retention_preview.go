package main

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func previewRetentionCLI(args []string, out io.Writer, now time.Time) error {
	if len(args) != 0 && len(args) != 3 {
		return fmt.Errorf("use history-retention-preview [STATION_DAYS MEDIA_DAYS TRACK_DAYS]")
	}
	var rule observation.HistoryRetention
	if len(args) == 0 {
		path, err := historyRetentionPath()
		if err != nil {
			return err
		}
		rule, err = readOptionalJSON[observation.HistoryRetention](path)
		if err != nil {
			return err
		}
	} else {
		fields := []*int{&rule.Stations, &rule.Media, &rule.Tracks}
		for i, arg := range args {
			value, err := strconv.Atoi(arg)
			if err != nil || value < 0 || value > 36500 {
				return fmt.Errorf("choose retention days from 0 to 36500")
			}
			*fields[i] = value
		}
	}
	sink := observation.OpenUserListeningSink()
	impact, err := sink.PreviewRetentionImpact(rule, now)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Retention days (0 keeps indefinitely) · stations %d · media %d · tracks %d\n", rule.Stations, rule.Media, rule.Tracks)
	fmt.Fprintf(out, "%d journal records would expire.\n", impact.Plan.Count)
	fmt.Fprintf(out, "Tunes %d → %d · stations %d → %d · tracks %d → %d · media %d → %d · time rows %d → %d\n",
		impact.Before.Tunes, impact.After.Tunes, impact.Before.Stations, impact.After.Stations, impact.Before.Tracks, impact.After.Tracks,
		impact.Before.Media, impact.After.Media, impact.Before.TimeRows, impact.After.TimeRows)
	_, err = fmt.Fprintf(out, "Saved tracks %d → %d · bookmarks, diagnostics, and calibration have separate storage.\n", impact.Before.Saved, impact.After.Saved)
	return err
}
