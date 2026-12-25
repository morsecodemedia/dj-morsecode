package main

import (
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type podcastCleanupRule struct {
	KeepNewest   int
	MaxAgeDays   int
	FinishedOnly bool
}

func podcastCleanupRules() map[string]podcastCleanupRule {
	path, err := appConfigPath("podcast-cleanup.json")
	if err != nil {
		return nil
	}
	rules, _ := readOptionalJSON[map[string]podcastCleanupRule](path)
	return rules
}

func (m model) cleanupCandidates(items []source.MediaItem, now time.Time) []source.MediaItem {
	rules := podcastCleanupRules()
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(a, b source.MediaItem) int { return b.PublishedAt.Compare(a.PublishedAt) })
	count := make(map[string]int)
	var output []source.MediaItem
	for _, item := range ordered {
		feed := item.Ref.Source.URI
		count[feed]++
		if episodeProtected(item) || progressKey(item) == progressKey(m.SourceMedia) || progressKey(item) == progressKey(m.PendingMedia) {
			continue
		}
		rule, ok := rules[feed]
		finished := m.episodeState(item) == episodeFinished
		if !ok {
			if finished {
				output = append(output, item)
			}
			continue
		}
		if rule.FinishedOnly && !finished {
			continue
		}
		if rule.KeepNewest > 0 && count[feed] > rule.KeepNewest ||
			rule.MaxAgeDays > 0 && !item.PublishedAt.IsZero() && item.PublishedAt.Before(now.AddDate(0, 0, -rule.MaxAgeDays)) {
			output = append(output, item)
		}
	}
	return output
}
