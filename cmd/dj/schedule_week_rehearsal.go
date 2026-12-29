package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func rehearseScheduleWeek(out io.Writer, now time.Time) error {
	rules, err := readDJSchedule()
	if err != nil {
		return err
	}
	folder, err := djSetFolder()
	if err != nil {
		return err
	}
	sets, err := readSavedDJSets(folder)
	if err != nil {
		return err
	}
	path, err := listeningProfilesPath()
	if err != nil {
		return err
	}
	profiles, err := readOptionalJSON[[]listeningProfile](path)
	if err != nil {
		return err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	radio.Stations = catalog.Stations()
	var names, profileNames []string
	for _, s := range sets {
		names = append(names, s.Name)
	}
	for _, p := range profiles {
		profileNames = append(profileNames, p.Name)
	}
	collectionDir, _ := stationCollectionsDir()
	collections, _ := readStationCollections(collectionDir)
	roots, _ := configuredLocalLibraries()
	base := model{MusicRoots: roots, MusicDirectory: configuredMusicDirectory()}
	entries := auditScheduleRules(rules, names, profileNames, now)
	type airing struct {
		at   time.Time
		rule djScheduleRule
	}
	var selected []airing
	for i, entry := range entries {
		for _, issue := range entry.Issues {
			fmt.Fprintf(out, "Rule %d · %s\n", i+1, issue)
		}
		cursor := now
		for range 8 {
			at, ok := nextDJOccurrence(entry.Rule, cursor)
			if !ok || !at.Before(now.AddDate(0, 0, 7)) {
				break
			}
			selected = append(selected, airing{at, entry.Rule})
			cursor = at.Add(time.Minute)
		}
	}
	slices.SortStableFunc(selected, func(a, b airing) int { return a.at.Compare(b.at) })
	var busyUntil time.Time
	for _, air := range selected {
		label := air.rule.Set
		if air.rule.Profile != "" {
			label += " · profile " + air.rule.Profile
		}
		fmt.Fprintf(out, "%s · %s\n", air.at.Format(time.RFC3339), label)
		if air.rule.AutoStart && air.at.Before(busyUntil) {
			fmt.Fprintln(out, "  Overlaps an earlier auto-start DJ Set.")
		}
		index := slices.IndexFunc(sets, func(s savedDJSet) bool { return strings.EqualFold(s.Name, air.rule.Set) })
		if index < 0 {
			continue
		}
		s := sets[index]
		m := base
		m.DJSet = djSet{Custom: s.Custom, Duration: slices.Index(setDurations, s.Length)}
		if m.DJSet.Duration < 0 {
			continue
		}
		stageAt := air.at
		for phase, stage := range s.Custom {
			length := m.DJSet.stageLength(phase)
			switch {
			case stage.ShowStation != "":
				if _, title, remaining, ok := m.stageBroadcastAt(phase, stageAt, now); ok {
					fmt.Fprintf(out, "  Stage %d · cached on-air show %q\n", phase+1, title)
					length = remaining
				} else {
					fmt.Fprintf(out, "  Stage %d · no matching cached airing · programmed radio fallback\n", phase+1)
				}
			case stage.QueueKind != "":
				if items, err := m.resolveStageItems(stage); err != nil || len(items) == 0 {
					fmt.Fprintf(out, "  Stage %d · queue source unavailable · wait for next stage\n", phase+1)
				}
			case stage.Collection != "":
				if !slices.ContainsFunc(collections, func(c stationCollection) bool { return strings.EqualFold(c.Name, stage.Collection) && len(c.IDs) > 0 }) {
					fmt.Fprintf(out, "  Stage %d · station collection unavailable\n", phase+1)
				}
			}
			stageAt = stageAt.Add(length)
		}
		if air.rule.AutoStart && stageAt.After(busyUntil) {
			busyUntil = stageAt
		}
	}
	if len(selected) == 0 {
		fmt.Fprintln(out, "No scheduled starts in the next seven days.")
	}
	return nil
}
