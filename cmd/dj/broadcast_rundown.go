package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

type broadcastRundown struct {
	PublicTitle string `json:",omitempty"`
	Name        string
	SlotSeconds int
	Segments    []broadcastSegment
}

type broadcastSegment struct {
	Kind, Title, File, Cue string
	Seconds                int
	ApprovedForBroadcast   bool
	Recovery               string `json:",omitempty"`
	RecoveryFallback       int    `json:",omitempty"`
}

func planBroadcastRundown(path string, out io.Writer) error {
	rundown, err := readOfflineAuditFile[broadcastRundown](path, 256<<10)
	if err != nil {
		return err
	}
	return writeBroadcastRundown(rundown, filepath.Dir(path), out)
}

func writeBroadcastRundown(rundown broadcastRundown, root string, out io.Writer) error {
	if err := validateBroadcastPublicTitle(rundown.PublicTitle); err != nil {
		return err
	}
	if rundown.PublicTitle != "" {
		fmt.Fprintf(out, "Public on-air title %q\n", rundown.PublicTitle)
	}
	if strings.TrimSpace(rundown.Name) == "" || len([]rune(rundown.Name)) > 100 ||
		rundown.SlotSeconds < 1 || rundown.SlotSeconds > 86400 || len(rundown.Segments) < 1 || len(rundown.Segments) > 250 {
		return fmt.Errorf("provide a short show name, a slot of at most 24 hours, and 1–250 segments")
	}
	fmt.Fprintf(out, "Broadcast rundown %q\n", rundown.Name)
	var elapsed time.Duration
	blocked := 0
	for i, item := range rundown.Segments {
		if item.Seconds < 1 || item.Seconds > 86400 || len([]rune(item.Cue)) > 500 ||
			strings.TrimSpace(item.Title) == "" || len([]rune(item.Title)) > 100 {
			return fmt.Errorf("invalid title, cue, or duration for segment %d", i+1)
		}
		if !validBroadcastSlotPolicy(item, rundown.Segments) {
			return fmt.Errorf("invalid recovery policy or fallback for segment %d", i+1)
		}
		duration := time.Duration(item.Seconds) * time.Second
		var issue string
		switch item.Kind {
		case "audio", "voice", "station-id":
			issue = broadcastAudioIssue(item, root)
		case "live":
			if item.File != "" {
				issue = "live segment requires a live input"
			}
		default:
			return fmt.Errorf("unknown segment kind at position %d", i+1)
		}
		fmt.Fprintf(out, "%d · %s–%s · %s · %q\n", i+1, elapsed, elapsed+duration, item.Kind, item.Title)
		if item.Cue != "" {
			fmt.Fprintf(out, "  Cue: %q\n", item.Cue)
		}
		if issue != "" {
			fmt.Fprintf(out, "  Review: %s\n", issue)
			blocked++
		}
		elapsed += duration
	}
	slot := time.Duration(rundown.SlotSeconds) * time.Second
	switch {
	case elapsed < slot:
		fmt.Fprintf(out, "%s unfilled in the slot.\n", slot-elapsed)
	case elapsed > slot:
		fmt.Fprintf(out, "Overruns the slot by %s.\n", elapsed-slot)
		blocked++
	default:
		fmt.Fprintln(out, "Fills the planned slot.")
	}
	if blocked > 0 {
		return fmt.Errorf("resolve %d rundown issues before use", blocked)
	}
	return nil
}
