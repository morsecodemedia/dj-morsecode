package main

import (
	"fmt"
	"io"
	"path/filepath"
	"time"
)

const broadcastPlansFile = "broadcast-plans.json"

type broadcastPlan struct {
	Rundown, Title string
	Start, End     time.Time
}

func saveBroadcastPlan(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 3 || !validQueueName(args[0]) {
		return fmt.Errorf("use dj broadcast-plan NAME RFC3339 RUNDOWN.json")
	}
	name := args[0]
	start, err := time.Parse(time.RFC3339, args[1])
	if err != nil {
		return fmt.Errorf("choose a start time in RFC3339")
	}
	file, err := filepath.Abs(args[2])
	if err != nil {
		return err
	}
	rundown, err := readOfflineAuditFile[broadcastRundown](file, 256<<10)
	if err != nil {
		return err
	}
	if err := writeBroadcastRundown(rundown, filepath.Dir(file), out); err != nil {
		return err
	}
	planned := broadcastPlan{file, rundown.Name, start, start.Add(time.Duration(rundown.SlotSeconds) * time.Second)}
	path, err := appConfigPath(broadcastPlansFile)
	if err != nil {
		return err
	}
	before, err := readOptionalJSON[map[string]broadcastPlan](path)
	if err != nil {
		return err
	}
	if conflict := checkBroadcastPlanConflict(before, name, planned); conflict != "" {
		return fmt.Errorf("planned slot overlaps %q", conflict)
	}
	fmt.Fprintf(out, "Save %q as a draft from %s to %s?\n", name, planned.Start.Format(time.RFC3339), planned.End.Format(time.RFC3339))
	confirmed, err := confirmTransfer(in, out)
	if err != nil || !confirmed {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[map[string]broadcastPlan](path)
		if err != nil {
			return err
		}
		a, b := latest[name], before[name]
		if a.Rundown != b.Rundown || a.Title != b.Title || !a.Start.Equal(b.Start) || !a.End.Equal(b.End) {
			return errStateChanged
		}
		if conflict := checkBroadcastPlanConflict(latest, name, planned); conflict != "" {
			return fmt.Errorf("planned slot overlaps %q", conflict)
		}
		if latest == nil {
			latest = make(map[string]broadcastPlan)
		}
		if _, found := latest[name]; !found && len(latest) >= 1000 {
			return fmt.Errorf("broadcast draft limit reached")
		}
		latest[name] = planned
		return saveStateJSON(path, latest)
	})
}

func checkBroadcastPlanConflict(plans map[string]broadcastPlan, name string, candidate broadcastPlan) string {
	for key, p := range plans {
		if key != name && p.Start.Before(candidate.End) && candidate.Start.Before(p.End) {
			return key
		}
	}
	return ""
}
