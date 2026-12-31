package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type mixedSetStage struct {
	Active    bool
	Remaining []source.MediaItem
	Current   source.MediaItem
	Position  time.Duration
}

func configureSetStage(name, number, kind, queue string) error {
	phase, err := strconv.Atoi(number)
	if err != nil || phase < 1 || phase > 3 || (kind != "queue" && kind != "smart" && kind != "radio" && kind != "show") {
		return fmt.Errorf("choose stage 1–3 and source queue, smart, radio, or show")
	}
	if kind != "radio" && kind != "show" && !validQueueName(queue) {
		return fmt.Errorf("choose the name of a saved queue")
	}
	dir, err := djSetFolder()
	if err != nil {
		return err
	}
	items, err := readSavedDJSets(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(items, func(item savedDJSet) bool { return strings.EqualFold(item.Name, name) })
	if i < 0 {
		return fmt.Errorf("saved DJ Set %q was not found", name)
	}
	before := items[i]
	set := before
	stage := set.Custom[phase-1]
	if stage.Minutes == 0 && kind != "radio" {
		stage.Minutes = int((set.Length / 3) / time.Minute)
		stage.MinEnergy, stage.MaxEnergy = set.Stages[phase-1], set.Stages[phase-1]
	}
	stage.ShowStation, stage.ShowTitle, stage.BroadcastSeconds = "", "", 0
	stage.Queue, stage.QueueKind = queue, kind
	if kind == "show" {
		station, title, ok := strings.Cut(queue, "|")
		if !ok || strings.TrimSpace(station) == "" || strings.TrimSpace(title) == "" {
			return fmt.Errorf("use STATION_ID|SHOW TITLE for a followed show")
		}
		stage.ShowStation, stage.ShowTitle = strings.TrimSpace(station), strings.TrimSpace(title)
	}
	if kind == "radio" || kind == "show" {
		stage.Queue, stage.QueueKind = "", ""
	}
	set.Custom[phase-1] = stage
	path := filepath.Join(dir, set.filename())
	return saveReviewedPreference(path, func() (savedDJSet, error) { return readOptionalJSON[savedDJSet](path) }, before, set)
}

func (m model) resolveStageItems(stage djSetStage) ([]source.MediaItem, error) {
	if stage.QueueKind == "queue" {
		dir, err := queuePresetsDir()
		if err != nil {
			return nil, err
		}
		queues, err := readNamedQueues(dir)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(queues, func(q namedQueue) bool { return strings.EqualFold(q.Name, stage.Queue) })
		if i < 0 {
			return nil, fmt.Errorf("named queue %q is unavailable", stage.Queue)
		}
		items, _ := m.reviewNamedQueue(queues[i])
		return items, nil
	}
	path, err := smartQueuePath()
	if err != nil {
		return nil, err
	}
	rules, err := readOptionalJSON[[]smartQueueRule](path)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rules, func(rule smartQueueRule) bool { return strings.EqualFold(rule.Name, stage.Queue) })
	if i < 0 {
		return nil, fmt.Errorf("smart queue %q is unavailable", stage.Queue)
	}
	rule := rules[i]
	preview := m.SmartQueues
	if rule.SavedTracks {
		next, _ := m.generateSmartQueue(rule)
		m = next.(model)
		results := m.SmartQueues.Preview
		m.SmartQueues = preview
		return results, nil
	}
	heard := make(map[string]bool)
	days, _ := strconv.Atoi(rule.UnheardDays)
	cutoff := time.Now().AddDate(0, 0, -days)
	for _, entry := range m.listeningEntries() {
		if entry.Kind == history.KindMedia && (days == 0 || entry.PlayedAt.After(cutoff)) {
			heard[progressKey(entry.Media)] = true
		}
	}
	items := m.cachedMusic(loadLocalIndex(localIndexPath()))
	folder := filepath.ToSlash(filepath.Clean(rule.Folder))
	items = slices.DeleteFunc(items, func(item source.MediaItem) bool {
		_, err := m.mediaPlaybackAddress(item)
		return err != nil || item.Kind != source.MediaTrack || heard[progressKey(item)] || !rule.matchesMetadata(item) ||
			folder != "." && !strings.HasPrefix(item.Ref.ID, folder+"/")
	})
	slices.SortStableFunc(items, func(a, b source.MediaItem) int { return strings.Compare(a.Ref.ID, b.Ref.ID) })
	return items, nil
}

func (m model) startMixedStage(now time.Time) (model, bool) {
	stage := m.DJSet.Custom[m.DJSet.Phase]
	if stage.QueueKind == "" {
		return m, false
	}
	m.MixedStage = mixedSetStage{Active: true}
	items, err := m.resolveStageItems(stage)
	if err != nil || len(items) == 0 {
		m.DJSet.StageResults[m.DJSet.Phase].QueueUnavailable = true
		if err != nil {
			m.PlaybackStatus = err.Error()
		} else {
			m.PlaybackStatus = "The DJ Set stage has no playable items."
		}
		return m, false
	}
	m.MixedStage.Remaining = items[:min(1000, len(items))]
	return m.playNextMixedStageItem(now)
}

func (m model) playNextMixedStageItem(now time.Time) (model, bool) {
	for len(m.MixedStage.Remaining) > 0 {
		item := m.MixedStage.Remaining[0]
		m.MixedStage.Remaining = m.MixedStage.Remaining[1:]
		next, started := m.loadSourceMediaForSet(item, false, true, false)
		if started {
			next.MixedStage.Current = item
			next.DJSet.StageResults[next.DJSet.Phase].QueueStarts++
			next.MixedStage.Position = 0
			return next.saveDJSetProgress(now, true), true
		}
		m = next
	}
	m.MixedStage.Current = source.MediaItem{}
	m.MixedStage.Position = 0
	m.PlaybackStatus = "Stage queue finished. The set will continue at the next stage."
	return m.saveDJSetProgress(now, true), false
}

func (m model) resumeMixedStage(set djSet, saved djSetProgress, now time.Time) (model, bool) {
	m.DJSet = set
	m.DJSet.Started = now.Add(-saved.Elapsed)
	m.ActiveIntent = set.Intent
	m.MixedStage = saved.Mixed
	if !saved.Mixed.Active {
		return m.startMixedStage(now)
	}
	if saved.Mixed.Current.Valid() {
		next, started := m.loadSourceMediaForSet(saved.Mixed.Current, false, true, false)
		if started {
			next.PendingMediaOffset = saved.Mixed.Position
			return next.saveDJSetProgress(now, true), true
		}
		m = next
	}
	return m.playNextMixedStageItem(now)
}

func (m model) previewMixedStage(stage djSetStage) string {
	if stage.ShowTitle != "" {
		return "Followed show · " + stage.ShowTitle
	}
	if stage.QueueKind == "" {
		return "Radio"
	}
	return stage.QueueKind + " · " + stage.Queue
}

func (m model) switchFromMixedStage(now time.Time) (model, bool) {
	if !m.MixedStage.Active {
		return m, false
	}
	m.MixedStage = mixedSetStage{}
	if m.Player != nil {
		_ = m.Player.Stop()
	}
	m = m.clearLoadedPlayback()
	return m.nextStation(), true
}

func (m model) startScheduledVibe(saved savedDJSet) model {
	m.DJSet = djSet{Vibe: slices.IndexFunc(radio.Presets, func(p radio.Preset) bool { return p.ID == saved.VibeID }), Duration: slices.Index(setDurations, saved.Length), Name: saved.Name, Custom: saved.Custom, Stages: saved.Stages}
	return m.updateDJSetKey("enter")
}
