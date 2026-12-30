package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

// rehearseSavedDJSet prints a read-only stage and dependency report for a saved set.
// It does not start playback, consume queues, or write application state.
func rehearseSavedDJSet(name string, out io.Writer) error {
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
		return fmt.Errorf("saved DJ set %q not found", name)
	}
	set := sets[index]
	state := portableState{Version: 1, DJSets: []savedDJSet{set}}
	fmt.Fprintf(out, "DJ Set %q · %s\n", set.Name, radio.Presets[indexPreset(set.VibeID)].Name)
	plan := djSet{Custom: set.Custom, Duration: slices.Index(setDurations, set.Length)}
	if plan.Duration < 0 {
		return fmt.Errorf("invalid saved set duration")
	}
	start := time.Duration(0)
	for i, label := range setStages {
		stage := set.Custom[i]
		fallback := ""
		if stage.Minutes == 0 && stage.ShowStation == "" && stage.QueueKind == "" {
			fallback = "vibe and target energy"
		}
		if stage.Collection != "" {
			collectionDir, e := stationCollectionsDir()
			collections, readErr := readStationCollections(collectionDir)
			if e != nil || readErr != nil || !slices.ContainsFunc(collections, func(c stationCollection) bool { return c.key() == stage.Collection }) {
				fallback = "automatic station selection"
			}
		}
		if stage.ShowStation != "" {
			shows, readErr := readFollowedRadioShows()
			if readErr != nil || !slices.ContainsFunc(shows, func(show followedRadioShow) bool {
				return show.StationID == stage.ShowStation && strings.EqualFold(show.Title, stage.ShowTitle)
			}) {
				fallback = "vibe and target energy"
			}
		}
		if stage.QueueKind != "" && stage.QueueKind == "queue" {
			queueDir, e := queuePresetsDir()
			queues, readErr := readNamedQueues(queueDir)
			if e != nil || readErr != nil || !slices.ContainsFunc(queues, func(q namedQueue) bool { return strings.EqualFold(q.Name, stage.Queue) }) {
				fallback = "vibe and target energy"
			}
		}
		if stage.QueueKind == "smart" {
			path, e := smartQueuePath()
			rules, readErr := readOptionalJSON[[]smartQueueRule](path)
			if e != nil || readErr != nil || !slices.ContainsFunc(rules, func(rule smartQueueRule) bool { return strings.EqualFold(rule.Name, stage.Queue) }) {
				fallback = "stage waits for its next boundary"
			}
		}
		end := start + plan.stageLength(i)
		fmt.Fprintf(out, "Stage %d · %s · target energy %d/5 · %s–%s", i+1, label, set.Stages[i], start, end)
		start = end
		if stage.Minutes > 0 {
			fmt.Fprintf(out, " · %d minutes", stage.Minutes)
		}
		if stage.Collection != "" {
			fmt.Fprintf(out, " · collection %s", stage.Collection)
		}
		if stage.ShowTitle != "" {
			fmt.Fprintf(out, " · show %s", stage.ShowTitle)
		}
		if stage.QueueKind != "" {
			fmt.Fprintf(out, " · %s %s", stage.QueueKind, stage.Queue)
		}
		if fallback != "" {
			fmt.Fprintf(out, " · fallback: %s", fallback)
		} else {
			fmt.Fprint(out, " · source available")
		}
		fmt.Fprintln(out)
	}
	return printPortableDJSetDependencies(state, func(item source.MediaItem) source.MediaItem { return item }, out)
}

func indexPreset(id string) int {
	for i, preset := range radio.Presets {
		if preset.ID == id {
			return i
		}
	}
	return 0
}

func simulateSavedSet(name, rawSeed string, out io.Writer, now time.Time) error {
	return simulateSavedSetWithStats(name, rawSeed, out, now, nil)
}

type setSimulationStats struct {
	stations                                             map[string]int
	visits, repeats, fallbacks, energyTotal, targetTotal int
}

func simulateSavedSetWithStats(name, rawSeed string, out io.Writer, now time.Time, stats *setSimulationStats) error {
	if stats == nil {
		stats = &setSimulationStats{}
	}
	stats.stations = make(map[string]int)
	visit := func(station radio.Station, target int) {
		if stats.stations[station.ID] > 0 {
			stats.repeats++
		}
		stats.stations[station.ID]++
		stats.visits++
		stats.energyTotal += station.Energy
		stats.targetTotal += target
	}

	seed, err := strconv.ParseUint(rawSeed, 10, 64)
	if err != nil {
		return fmt.Errorf("provide a nonnegative simulation seed")
	}
	dir, err := djSetFolder()
	if err != nil {
		return err
	}
	sets, err := readSavedDJSets(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(sets, func(s savedDJSet) bool { return strings.EqualFold(s.Name, name) })
	if i < 0 {
		return fmt.Errorf("saved DJ set %q not found", name)
	}
	m, err := stationSimulationModel()
	if err != nil {
		return err
	}
	set := sets[i]
	started := now
	preset := radio.Presets[indexPreset(set.VibeID)]
	m.DJSet = djSet{Intent: radio.VibeIntent(preset), Custom: set.Custom, Stages: set.Stages, Duration: slices.Index(setDurations, set.Length)}
	if m.DJSet.Duration < 0 {
		return fmt.Errorf("invalid saved DJ Set duration")
	}
	m.StationRandom = rand.New(rand.NewPCG(seed, 0)).IntN
	fmt.Fprintf(out, "%s · sampled from current local state · seed %d\n", set.Name, seed)
	for phase, stage := range set.Custom {
		m.DJSet.Phase = phase
		fmt.Fprintf(out, "%s · %s\n", setStages[phase], now.Format(time.RFC3339))
		length := m.DJSet.stageLength(phase)
		if stage.QueueKind != "" {
			m.MusicRoots, _ = configuredLocalLibraries()
			m.MusicDirectory = configuredMusicDirectory()
			items, err := m.resolveStageItems(stage)
			if err != nil || len(items) == 0 {
				stats.fallbacks++
				fmt.Fprintln(out, "  Queue unavailable · wait for next stage")
			} else {
				fmt.Fprintf(out, "  %d playable queue items\n", len(items))
			}
			now = now.Add(length)
			continue
		}
		if station, title, remaining, ok := m.stageBroadcastAt(phase, now, started); ok {
			fmt.Fprintf(out, "  Followed show %q on %s\n", title, station.ID)
			visit(station, m.DJSet.target(phase))
			m.StationHistory.Add(station.ID, now)
			m.CurrentStationID = station.ID
			now = now.Add(remaining)
			continue
		}
		if stage.ShowStation != "" {
			stats.fallbacks++
			fmt.Fprintln(out, "  Followed show unavailable · programmed radio fallback")
		}
		for elapsed := time.Duration(0); elapsed < length; elapsed += stationRotationInterval {
			station, reasons, ok := m.chooseSetStation(m.automaticExclusions())
			if !ok {
				stats.fallbacks++
				fmt.Fprintln(out, "  No eligible station · wait for next stage")
				break
			}
			visit(station, m.DJSet.target(phase))
			if slices.ContainsFunc(reasons, func(reason string) bool {
				return strings.Contains(reason, "required relaxing") || strings.Contains(reason, "No eligible station at the target")
			}) {
				stats.fallbacks++
			}
			fmt.Fprintf(out, "  %s · %s\n", elapsed, station.ID)
			for _, reason := range reasons {
				fmt.Fprintln(out, "    "+reason)
			}
			m.StationHistory.Add(station.ID, now.Add(elapsed))
			m.CurrentStationID = station.ID
		}
		now = now.Add(length)
	}
	return nil
}

func compareSavedSets(args []string, out io.Writer) error {
	if len(args) != 4 {
		return fmt.Errorf("use dj set-compare FIRST SECOND SEED RFC3339_START")
	}
	at, err := time.Parse(time.RFC3339, args[3])
	if err != nil {
		return err
	}
	var stats [2]setSimulationStats
	for i := range stats {
		if err := simulateSavedSetWithStats(args[i], args[2], io.Discard, at, &stats[i]); err != nil {
			return err
		}
	}
	overlap := 0
	for id := range stats[0].stations {
		if stats[1].stations[id] > 0 {
			overlap++
		}
	}
	for i, row := range stats {
		fmt.Fprintf(out, "%q · %d unique stations · %d visits · %d repeats · %d fallbacks", args[i], len(row.stations), row.visits, row.repeats, row.fallbacks)
		if row.visits > 0 {
			fmt.Fprintf(out, " · mean energy %.1f of %.1f target", float64(row.energyTotal)/float64(row.visits), float64(row.targetTotal)/float64(row.visits))
		}
		fmt.Fprintln(out)
	}
	_, err = fmt.Fprintf(out, "%d shared stations\n", overlap)
	return err
}
