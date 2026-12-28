package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func exportListeningPack(name, destination string) error {
	dir, err := djSetFolder()
	if err != nil {
		return err
	}
	sets, err := readSavedDJSets(dir)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(sets, func(set savedDJSet) bool { return strings.EqualFold(set.Name, name) })
	if index < 0 {
		return fmt.Errorf("DJ Set %q was not found", name)
	}
	set := sets[index]
	dir, err = stationCollectionsDir()
	if err != nil {
		return err
	}
	collections, err := readStationCollections(dir)
	if err != nil {
		return err
	}
	dir, err = queuePresetsDir()
	if err != nil {
		return err
	}
	queues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	path, err := smartQueuePath()
	if err != nil {
		return err
	}
	rules, err := readOptionalJSON[[]smartQueueRule](path)
	if err != nil {
		return err
	}
	pack := portableState{Version: 1, DJSets: []savedDJSet{set}}
	var shows []followedRadioShow
	showsLoaded := false
	for _, stage := range set.Custom {
		if stage.ShowStation != "" {
			if !showsLoaded {
				shows, err = readFollowedRadioShows()
				if err != nil {
					return err
				}
				showsLoaded = true
			}
			for _, show := range shows {
				if show.StationID == stage.ShowStation && strings.EqualFold(show.Title, stage.ShowTitle) {
					show.ReminderMinutes = 0
					if !slices.Contains(pack.FollowedShows, show) {
						pack.FollowedShows = append(pack.FollowedShows, show)
					}
				}
			}
		}
		if stage.Collection != "" && !slices.ContainsFunc(pack.StationCollections, func(c stationCollection) bool { return c.key() == stage.Collection }) {
			i := slices.IndexFunc(collections, func(c stationCollection) bool { return c.key() == stage.Collection })
			if i < 0 {
				return fmt.Errorf("a station collection for %q is missing", name)
			}
			pack.StationCollections = append(pack.StationCollections, collections[i])
		}
		switch stage.QueueKind {
		case "queue":
			match := func(queue namedQueue) bool { return strings.EqualFold(queue.Name, stage.Queue) }
			if slices.ContainsFunc(pack.NamedQueues, match) {
				continue
			}
			i := slices.IndexFunc(queues, match)
			if i < 0 {
				return fmt.Errorf("named queue %q is missing", stage.Queue)
			}
			kept := namedQueue{Name: queues[i].Name, Items: exportPortableQueue(queues[i].Items)}
			if len(kept.Items) == 0 {
				return fmt.Errorf("named queue %q has no portable items", stage.Queue)
			}
			pack.NamedQueues = append(pack.NamedQueues, kept)
		case "smart":
			match := func(rule smartQueueRule) bool { return strings.EqualFold(rule.Name, stage.Queue) }
			if slices.ContainsFunc(pack.SmartRules, match) {
				continue
			}
			i := slices.IndexFunc(rules, match)
			if i < 0 {
				return fmt.Errorf("smart queue %q is missing", stage.Queue)
			}
			pack.SmartRules = append(pack.SmartRules, rules[i])
		}
	}
	file, err := stateFile(destination)
	if err != nil {
		return err
	}
	return finishStateExport(file, json.NewEncoder(file).Encode(pack))
}
