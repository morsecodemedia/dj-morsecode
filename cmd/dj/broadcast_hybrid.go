package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

type broadcastRunClock struct {
	started          time.Time
	index            int
	hosting          bool
	warned           int
	fallback         int
	recoveryFallback int
	recoverySkip     bool
}

type broadcastSlot struct {
	index      int
	start, end time.Duration
}

func broadcastSlotAt(segments []broadcastSegment, elapsed time.Duration) (broadcastSlot, bool) {
	var start time.Duration
	if elapsed < 0 {
		return broadcastSlot{}, false
	}
	for i, segment := range segments {
		end := start + time.Duration(segment.Seconds)*time.Second
		if elapsed < end {
			return broadcastSlot{index: i + 1, start: start, end: end}, true
		}
		start = end
	}
	return broadcastSlot{}, false
}

func (p *liveProgram) hybridCommand(ctx context.Context, mic *liveMicControls, line string, onAir bool, now time.Time, out io.Writer) bool {
	words := strings.Fields(line)
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "auto":
		if !onAir || len(p.segments) == 0 {
			fmt.Fprintln(out, "A confirmed source and rundown are required.")
		} else if !p.clock.started.IsZero() {
			fmt.Fprintln(out, "Rundown automation is already active.")
		} else {
			p.clock.started, p.clock.index, p.clock.warned = now, 0, 0
			p.tickHybrid(ctx, mic, now, out)
		}
	case "fallback":
		if len(words) != 2 {
			fmt.Fprintln(out, "Use fallback NUMBER to choose approved local audio.")
			break
		}
		index, _ := strconv.Atoi(words[1])
		if _, _, err := p.audioSegment(index); err != nil {
			fmt.Fprintln(out, err)
		} else {
			p.clock.fallback = index
			fmt.Fprintf(out, "Fallback set to segment %d.\n", index)
		}
	case "host", "return":
		slot, active := broadcastSlotAt(p.segments, now.Sub(p.clock.started))
		if !onAir || p.clock.started.IsZero() || !active || slot.index != p.clock.index ||
			p.segments[slot.index-1].Kind != "live" {
			fmt.Fprintln(out, "Wait until a live slot opens.")
		} else if words[0] == "host" {
			p.stopProgramAudio()
			p.clock.hosting = true
			mic.muted.Store(false)
			fmt.Fprintln(out, "Host is live until the next cue.")
		} else {
			mic.muted.Store(true)
			p.clock.hosting = false
			p.startHybridFallback(ctx, out)
			fmt.Fprintf(out, "Returned to automation. Next cue in %s.\n", (slot.end - now.Sub(p.clock.started)).Round(time.Second))
		}
	case "next":
		slot, active := broadcastSlotAt(p.segments, now.Sub(p.clock.started))
		if p.clock.started.IsZero() || !active {
			fmt.Fprintln(out, "No active rundown.")
			break
		}
		if slot.index == len(p.segments) {
			fmt.Fprintf(out, "Rundown ends in %s.\n", (slot.end - now.Sub(p.clock.started)).Round(time.Second))
		} else {
			fmt.Fprintf(out, "Next in %s · %q.\n", (slot.end - now.Sub(p.clock.started)).Round(time.Second), p.segments[slot.index].Title)
		}
	default:
		return false
	}
	return true
}

func (p *liveProgram) tickHybrid(ctx context.Context, mic *liveMicControls, now time.Time, out io.Writer) {
	if p.clock.started.IsZero() {
		return
	}
	slot, active := broadcastSlotAt(p.segments, now.Sub(p.clock.started))
	if !active {
		mic.muted.Store(true)
		p.stopProgramAudio()
		p.clock.started, p.clock.hosting = time.Time{}, false
		fmt.Fprintln(out, "Rundown complete. Microphone muted.")
		return
	}
	if p.clock.index == slot.index {
		if p.clock.warned != slot.index && slot.index < len(p.segments) && slot.end-now.Sub(p.clock.started) <= 3*time.Second {
			p.clock.warned = slot.index
			fmt.Fprintf(out, "Next cue in %s · %q.\n", (slot.end - now.Sub(p.clock.started)).Round(time.Second), p.segments[slot.index].Title)
		}
		if p.segments[slot.index-1].Kind == "live" && !p.clock.hosting && !p.clock.recoverySkip && (p.clock.recoveryFallback > 0 || p.clock.fallback > 0) && p.mixer.bed.Load() == nil {
			p.startHybridFallback(ctx, out)
		}
		return
	}
	p.clock.index, p.clock.hosting, p.clock.recoveryFallback, p.clock.recoverySkip = slot.index, false, 0, false
	mic.muted.Store(true)
	p.stopProgramAudio()
	segment := p.segments[slot.index-1]
	fmt.Fprintf(out, "Rundown cue %d · %q · %s\n", slot.index, segment.Title, segment.Kind)
	if segment.Kind == "live" {
		fmt.Fprintln(out, "Use host to open the microphone. Until then the fallback plays if configured.")
		p.startHybridFallback(ctx, out)
		return
	}
	if _, err := p.take(ctx, slot.index); err != nil {
		fmt.Fprintln(out, "Rundown audio unavailable.")
		p.startHybridFallback(ctx, out)
	}
}

func (p *liveProgram) startHybridFallback(ctx context.Context, out io.Writer) {
	index := p.clock.fallback
	if p.clock.recoveryFallback > 0 {
		index = p.clock.recoveryFallback
	}
	if index == 0 {
		return
	}
	if _, err := p.take(ctx, index); err != nil {
		fmt.Fprintln(out, "Fallback audio unavailable. Continuing with silence.")
		p.clock.fallback, p.clock.recoveryFallback = 0, 0
	}
}

func (p *liveProgram) stopProgramAudio() {
	p.mixer.replaceBed(nil)
	p.bedDone, p.bedIndex = nil, 0
}
