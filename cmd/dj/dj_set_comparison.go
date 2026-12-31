package main

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type setStagePlan struct {
	Source   string
	Duration time.Duration
	Energy   int
}

type setStageResult struct {
	QueueStarts                                                       int
	QueueUnavailable, FollowedShow, ShowUnavailable, EndpointRecovery bool
}

func (s djSet) recapPlan() [3]setStagePlan {
	var plan [3]setStagePlan
	for i, stage := range s.Custom {
		s.Custom[i].BroadcastSeconds = 0
		label := "radio"
		if stage.QueueKind != "" {
			label = stage.QueueKind + " " + stage.Queue
		} else if stage.ShowStation != "" {
			label = "followed show " + stage.ShowTitle
		}
		plan[i] = setStagePlan{label, s.stageLength(i), s.target(i)}
	}
	return plan
}

func compareDJSetRecap(name string, out io.Writer) error {
	path, err := appConfigPath("dj-set-recaps.json")
	if err != nil {
		return err
	}
	recaps, err := (model{DJSetProgressPath: filepath.Join(filepath.Dir(path), "dj-set-progress.json")}).readSetRecaps()
	if err != nil {
		return err
	}
	index := slices.IndexFunc(recaps, func(recap setRecap) bool { return strings.EqualFold(name, recap.Name) })
	if index < 0 {
		return fmt.Errorf("no recording of a DJ Set run named %q", name)
	}
	recap := recaps[index]
	if recap.Plan == ([3]setStagePlan{}) {
		return fmt.Errorf("this older run has no saved plan; newer runs capture stage evidence")
	}
	fmt.Fprintf(out, "%q · %s\n", recap.Name, recap.FinishedAt.Local().Format(time.RFC1123))
	for i, plan := range recap.Plan {
		result := recap.Results[i]
		var actual []string
		for _, visit := range recap.Visits {
			if visit.Phase == i {
				actual = append(actual, fmt.Sprintf("%q (%d/5)", visit.Name, visit.Energy))
			}
		}
		if result.QueueStarts > 0 {
			actual = append(actual, fmt.Sprintf("%d queue items started", result.QueueStarts))
		}
		if result.QueueUnavailable {
			actual = append(actual, "queue unavailable or empty")
		}
		if result.FollowedShow {
			actual = append(actual, "followed show selected")
		}
		if result.ShowUnavailable {
			actual = append(actual, "followed show unavailable; normal selection used")
		}
		if result.EndpointRecovery {
			actual = append(actual, "endpoint recovery used")
		}
		if len(actual) == 0 {
			actual = append(actual, "no confirmed playback recorded")
		}
		fmt.Fprintf(out, "%s · planned %q for %s, energy %d/5 · %s\n", setStages[i], plan.Source, plan.Duration, plan.Energy, strings.Join(actual, " · "))
	}
	if !recap.Complete {
		fmt.Fprintln(out, "Set ended early.")
		if recap.FinishReason != "" {
			fmt.Fprintln(out, recap.FinishReason)
		}
	}
	return nil
}
