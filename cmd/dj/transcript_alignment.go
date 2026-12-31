package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
)

const maxTranscriptAlignmentSegments = 31
const maxTranscriptAlignmentTime = 100_000_000 * time.Second

type transcriptAlignmentSegment struct {
	Start  time.Duration
	Offset time.Duration
}

func parseTranscriptAlignmentSegments(args []string) ([]transcriptAlignmentSegment, error) {
	segments := make([]transcriptAlignmentSegment, 0, len(args))
	for _, arg := range args {
		start, offset, ok := strings.Cut(arg, "=")
		at, startErr := time.ParseDuration(start)
		shift, offsetErr := time.ParseDuration(offset)
		if !ok || startErr != nil || offsetErr != nil {
			return nil, fmt.Errorf("invalid transcript segment %q. Use a publisher time and offset such as 15m=+4.5s", arg)
		}
		segments = append(segments, transcriptAlignmentSegment{Start: at, Offset: shift})
	}
	return segments, nil
}

func applyTranscriptSegments(data podcast.Transcript, initial time.Duration, segments []transcriptAlignmentSegment) (podcast.Transcript, error) {
	if !data.Timed || len(segments) == 0 || len(segments) > maxTranscriptAlignmentSegments {
		return podcast.Transcript{}, fmt.Errorf("use piecewise alignment with a timed transcript and up to %d later segments", maxTranscriptAlignmentSegments)
	}
	var lastBoundary time.Duration
	for _, segment := range segments {
		if segment.Start <= lastBoundary || segment.Start >= maxTranscriptAlignmentTime {
			return podcast.Transcript{}, fmt.Errorf("segment starts must increase in publisher time after 0s")
		}
		if segment.Offset < -30*time.Minute || segment.Offset > 30*time.Minute {
			return podcast.Transcript{}, fmt.Errorf("each offset must be within 30 minutes of publisher time")
		}
		lastBoundary = segment.Start
	}

	result := data
	result.Cues = slices.Clone(data.Cues)
	var segmentIndex int
	var priorStart, priorAlignedStart, priorEnd, segmentEnd time.Duration
	var found bool
	shift := initial
	for i, cue := range data.Cues {
		if cue.Untimed {
			continue
		}
		if cue.Start < priorStart || cue.Start >= maxTranscriptAlignmentTime ||
			cue.End < 0 || cue.End >= maxTranscriptAlignmentTime || (cue.End > 0 && cue.End <= cue.Start) {
			return podcast.Transcript{}, fmt.Errorf("timed cues must be in valid publisher order")
		}
		priorStart = cue.Start
		if segmentIndex < len(segments) && cue.Start >= segments[segmentIndex].Start {
			if !found {
				return podcast.Transcript{}, fmt.Errorf("each segment must contain a timed cue")
			}
			priorEnd = segmentEnd
			shift = segments[segmentIndex].Offset
			segmentIndex++
			found = false
		}
		if segmentIndex < len(segments) && (cue.Start >= segments[segmentIndex].Start || cue.End > segments[segmentIndex].Start) {
			return podcast.Transcript{}, fmt.Errorf("place each segment boundary between timed cues")
		}
		aligned := &result.Cues[i]
		aligned.Start = cue.Start + shift
		if aligned.Start < 0 || aligned.Start < priorEnd || (!found && segmentIndex > 0 && aligned.Start <= priorAlignedStart) {
			return podcast.Transcript{}, fmt.Errorf("chosen offsets move cues before playback starts or overlap an earlier segment")
		}
		if cue.End > 0 {
			aligned.End = cue.End + shift
		}
		segmentEnd = max(segmentEnd, aligned.Start, aligned.End)
		priorAlignedStart = aligned.Start
		found = true
	}
	if !found || segmentIndex != len(segments) {
		return podcast.Transcript{}, fmt.Errorf("each segment must contain a timed cue")
	}
	return result, nil
}
