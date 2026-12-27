package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func printPortableDJSetDependencies(state portableState, restore func(source.MediaItem) source.MediaItem, out io.Writer) error {
	if len(state.DJSets) == 0 {
		return nil
	}
	dir, err := stationCollectionsDir()
	if err != nil {
		return err
	}
	localCollections, err := readStationCollections(dir)
	if err != nil {
		return err
	}
	dir, err = queuePresetsDir()
	if err != nil {
		return err
	}
	localQueues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	path, err := smartQueuePath()
	if err != nil {
		return err
	}
	localRules, err := readOptionalJSON[[]smartQueueRule](path)
	if err != nil {
		return err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stationIDs := make(map[string]bool)
	for _, station := range catalog.Stations() {
		stationIDs[station.ID] = true
		for _, alias := range station.Aliases {
			stationIDs[alias] = true
		}
	}
	localShows, err := readFollowedRadioShows()
	if err != nil {
		return err
	}
	for _, set := range state.DJSets {
		if !set.valid() {
			continue
		}
		for index, stage := range set.Custom {
			report := func(message string) {
				fmt.Fprintf(out, "DJ Set %q · stage %d · %s\n", set.Name, index+1, message)
			}
			if stage.Collection != "" {
				match := func(collection stationCollection) bool { return collection.key() == stage.Collection }
				collection, found := firstMatching(localCollections, state.StationCollections, match)
				if !found || len(collection.IDs) == 0 {
					report("station collection unavailable")
				} else {
					resolved := 0
					for _, id := range collection.IDs {
						if stationIDs[id] {
							resolved++
						}
					}
					report(fmt.Sprintf("station collection %q · %d/%d stations resolve", collection.Name, resolved, len(collection.IDs)))
				}
			}
			switch stage.QueueKind {
			case "queue":
				match := func(queue namedQueue) bool { return strings.EqualFold(queue.Name, stage.Queue) }
				if slices.ContainsFunc(localQueues, match) {
					report(fmt.Sprintf("uses local named queue %q", stage.Queue))
				} else if queue, found := firstMatching(state.NamedQueues, nil, match); found {
					available := 0
					for _, item := range queue.Items {
						if restore(item).Valid() {
							available++
						}
					}
					report(fmt.Sprintf("named queue %q · %d/%d items can be imported", queue.Name, available, len(queue.Items)))
				} else {
					report(fmt.Sprintf("missing named queue %q", stage.Queue))
				}
			case "smart":
				match := func(rule smartQueueRule) bool { return strings.EqualFold(rule.Name, stage.Queue) }
				if slices.ContainsFunc(localRules, match) {
					report(fmt.Sprintf("uses local smart queue %q", stage.Queue))
				} else if slices.ContainsFunc(state.SmartRules, match) {
					report(fmt.Sprintf("imports smart queue rule %q", stage.Queue))
				} else {
					report(fmt.Sprintf("missing smart queue rule %q", stage.Queue))
				}
			}
			if stage.ShowStation != "" {
				match := func(show followedRadioShow) bool {
					return show.StationID == stage.ShowStation && strings.EqualFold(show.Title, stage.ShowTitle) && validPortableFollowedShow(show)
				}
				if !stationIDs[stage.ShowStation] {
					report(fmt.Sprintf("show %q requires station %q on this device", ui.PlainLine(stage.ShowTitle), ui.PlainLine(stage.ShowStation)))
				} else if !slices.ContainsFunc(localShows, match) {
					if slices.ContainsFunc(state.FollowedShows, match) {
						report(fmt.Sprintf("imports followed show %q", ui.PlainLine(stage.ShowTitle)))
					} else {
						report(fmt.Sprintf("show %q must be followed on this device", ui.PlainLine(stage.ShowTitle)))
					}
				}
			}
		}
	}
	return nil
}

func firstMatching[T any](first, second []T, match func(T) bool) (T, bool) {
	if i := slices.IndexFunc(first, match); i >= 0 {
		return first[i], true
	}
	if i := slices.IndexFunc(second, match); i >= 0 {
		return second[i], true
	}
	var zero T
	return zero, false
}
