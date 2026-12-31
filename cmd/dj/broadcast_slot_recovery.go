package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

var errBroadcastSourceInterrupted = errors.New("broadcast source closed before all audio was sent")

type broadcastRecoverySlot struct {
	Start, End time.Duration
	Action     string
	Fallback   int
}

func validBroadcastSlotPolicy(segment broadcastSegment, all []broadcastSegment) bool {
	switch segment.Recovery {
	case "", "skip", "stop":
		return segment.RecoveryFallback == 0
	case "fallback":
		n := segment.RecoveryFallback
		return n >= 1 && n <= len(all) && all[n-1].Kind != "live" && all[n-1].ApprovedForBroadcast
	default:
		return false
	}
}

func broadcastRecoveryPlan(segments []broadcastSegment) []broadcastRecoverySlot {
	if !slices.ContainsFunc(segments, func(s broadcastSegment) bool { return s.Recovery != "" }) {
		return nil
	}
	var start time.Duration
	slots := make([]broadcastRecoverySlot, len(segments))
	for i, segment := range segments {
		end := start + time.Duration(segment.Seconds)*time.Second
		slots[i] = broadcastRecoverySlot{start, end, segment.Recovery, segment.RecoveryFallback}
		start = end
	}
	return slots
}

func sendRecoverableBroadcast(ctx context.Context, path string, airing broadcastAiring, out io.Writer,
	send func(context.Context, string, time.Duration) error) error {
	full := airing.End.Sub(airing.Start)
	started := time.Now()
	err := send(ctx, path, full)
	for retry := 1; retry <= 2 && len(airing.Recovery) > 0 && errors.Is(err, errBroadcastSourceInterrupted); retry++ {
		at := time.Since(started)
		index := slices.IndexFunc(airing.Recovery, func(slot broadcastRecoverySlot) bool { return slot.Start <= at && at < slot.End })
		if index < 0 {
			return err
		}
		slot := airing.Recovery[index]
		if slot.Action != "skip" && slot.Action != "fallback" {
			return err
		}
		fmt.Fprintf(out, "Source interrupted in slot %d. Recovery attempt %d of 2.\n", index+1, retry)
		err = retryBroadcastSlot(ctx, path, slot, airing.Recovery, started, full, airing.PublicTitle, send)
	}
	return err
}

func retryBroadcastSlot(ctx context.Context, path string, slot broadcastRecoverySlot, slots []broadcastRecoverySlot,
	started time.Time, full time.Duration, title string, send func(context.Context, string, time.Duration) error) error {
	if slot.End > full || slot.End <= 0 {
		return fmt.Errorf("invalid saved recovery boundaries")
	}
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	offset := max(slot.End, time.Since(started))
	remaining := full - offset
	fallbackDuration := time.Duration(0)
	if slot.Action == "fallback" && slot.Fallback >= 1 && slot.Fallback <= len(slots) {
		fallbackDuration = max(0, slot.End-time.Since(started))
	}
	if remaining <= 0 && fallbackDuration == 0 {
		return fmt.Errorf("no scheduled program audio remains")
	}

	dir, err := os.MkdirTemp(filepath.Dir(path), "broadcast-recovery-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	output := filepath.Join(dir, "recovery.ogg")
	seconds := func(t time.Duration) string { return fmt.Sprintf("%.6f", t.Seconds()) }
	args := []string{"-nostdin", "-loglevel", "error"}
	var filter string
	if fallbackDuration > 0 {
		fallback := slots[slot.Fallback-1]
		if fallback.Start < 0 || fallback.End > full || fallback.End <= fallback.Start {
			return fmt.Errorf("invalid saved fallback boundaries")
		}
		args = append(args, "-ss", seconds(fallback.Start), "-t", seconds(min(fallbackDuration, fallback.End-fallback.Start)), "-i", path)
		filter = "[0:a]apad,atrim=duration=" + seconds(fallbackDuration) + "[fallback];"
	}
	if remaining > 0 {
		args = append(args, "-ss", seconds(offset), "-i", path)
	}
	switch {
	case fallbackDuration > 0 && remaining > 0:
		filter += "[fallback][1:a]concat=n=2:v=0:a=1[out]"
	case fallbackDuration > 0:
		filter += "[fallback]anull[out]"
	}
	if filter != "" {
		args = append(args, "-filter_complex", filter, "-map", "[out]")
	}
	duration := max(0, remaining) + fallbackDuration
	if err := validateBroadcastPublicTitle(title); err != nil {
		return err
	}
	args = append(args, broadcastTitleArgs(title)...)
	args = append(args, "-t", seconds(duration), "-c:a", "libopus", "-b:a", "96k", "-vbr", "off", output)
	prepare, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(prepare, "ffmpeg", args...)
	cmd.Env = broadcastEncoderEnvironment()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("could not prepare the remaining approved broadcast audio")
	}
	if wait := time.Until(started.Add(offset - fallbackDuration)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	return send(ctx, output, duration)
}
