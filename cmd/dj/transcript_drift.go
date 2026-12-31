package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type transcriptShift struct{ At, Before, After time.Duration }

func detectTranscriptShift(before, after podcast.Transcript) (transcriptShift, bool) {
	if !before.Timed || !after.Timed {
		return transcriptShift{}, false
	}
	type anchor struct {
		at    time.Duration
		count int
	}
	index := func(data podcast.Transcript) map[string]anchor {
		positions := make(map[string]anchor)
		for _, cue := range data.Cues {
			if cue.Untimed || len(cue.Text) < 20 {
				continue
			}
			key := transcriptCueIdentity(cue)
			prior := positions[key]
			positions[key] = anchor{cue.Start, prior.count + 1}
		}
		return positions
	}
	old, newer := index(before), index(after)
	type delta struct{ at, shift time.Duration }
	var matches []delta
	for key, a := range old {
		b := newer[key]
		if a.count == 1 && b.count == 1 {
			matches = append(matches, delta{a.at, b.at - a.at})
		}
	}
	slices.SortFunc(matches, func(a, b delta) int {
		if a.at < b.at {
			return -1
		}
		if a.at > b.at {
			return 1
		}
		return 0
	})
	for i := 3; i+3 <= len(matches); i++ {
		left, right := matches[i-1].shift, matches[i].shift
		if (right - left).Abs() < 2*time.Second {
			continue
		}
		stable := true
		for j := range 3 {
			stable = stable && (matches[i-1-j].shift-left).Abs() <= 500*time.Millisecond &&
				(matches[i+j].shift-right).Abs() <= 500*time.Millisecond
		}
		if stable {
			return transcriptShift{matches[i].at, left, right}, true
		}
	}
	return transcriptShift{}, false
}

func reportTranscriptDrift(ctx context.Context, args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf("use transcript-drift FEED_URL EPISODE_ID")
	}
	items, err := cachedFeedEpisodes(args[0])
	if err != nil {
		return err
	}
	i := slices.IndexFunc(items, func(item source.MediaItem) bool { return item.Ref.ID == args[1] })
	if i < 0 {
		return fmt.Errorf("unknown cached episode")
	}
	item := items[i]
	saved := cachedTranscript(item)
	if len(saved.Data.Cues) == 0 || saved.Enclosure != enclosureIdentity(item) {
		return fmt.Errorf("cache a timed transcript for this enclosure before comparing")
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	current, version, err := podcast.ReadTranscriptVersion(ctx, item, saved.Version)
	if err != nil || version != saved.Version {
		return fmt.Errorf("the same publisher transcript version is unavailable")
	}
	if shift, found := detectTranscriptShift(saved.Data, current); found {
		_, err = fmt.Fprintf(out, "Cue offsets change near %s · %s before · %s after. Check the audio edition before using cue times.\n", shift.At, shift.Before, shift.After)
		return err
	}
	_, err = fmt.Fprintln(out, "No sustained shift detected in uniquely matching cues.")
	return err
}
