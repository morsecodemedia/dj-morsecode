package main

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type scheduleBlindBlock struct {
	MusicPercent                int
	MusicLibraries              []string
	Start, End                  time.Time
	Weekdays                    []string
	From, Until                 string
	Genre, Mood, Collection     string
	RotateMinutes, RepeatWindow int
	MinEnergy, MaxEnergy        int
}

type scheduledListen struct {
	Start, End                         time.Time
	Title, StationID, ShowID, AiringID string
	Set                                *savedDJSet
	Blind                              *scheduleBlindBlock
}

type playScheduleState struct {
	Policy          scheduleTransitionPolicy
	BlindMedia      int64
	BlindMusic      []source.MediaItem
	BlindRemote     *blindRemoteMusicRequest
	BlindRemoteBusy bool
	RecentMedia     []source.ItemRef
	BlindStation    string
	Skipped         map[int]bool
	Enabled, Paused bool
	Until           time.Time
	Current         int
	LastPick        time.Time
	Slots           []scheduledListen
}

func (m model) preparePlaySchedule(now time.Time) (playScheduleState, error) {
	policy, err := readScheduleTransitionPolicy()
	if err != nil {
		return playScheduleState{}, err
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	until := midnight.AddDate(0, 0, 1)
	var slots []scheduledListen
	unfollowed := make(map[string]bool)
	for _, e := range m.ShowCalendar.Entries {
		p := e.Program
		if !p.Cancelled && p.End.After(now) && p.Start.Before(until) {
			slots = append(slots, scheduledListen{Start: p.Start, End: p.End, Title: p.Title, StationID: e.Show.StationID, ShowID: p.ShowID, AiringID: icalUID(e.Show, p)})
		}
	}
	if m.ShowCalendar.Agenda != nil {
		rows, _, err := collectShowAgenda([]string{now.Format(time.DateOnly), "day", "radio"}, now)
		if err != nil {
			return playScheduleState{}, err
		}
		for _, row := range rows {
			if row.Cancelled || !row.End.After(now) || slices.ContainsFunc(slots, func(slot scheduledListen) bool {
				return slot.AiringID == row.ID
			}) {
				continue
			}
			slots = append(slots, scheduledListen{Start: row.Start, End: row.End, Title: row.Title, StationID: row.Source, ShowID: row.ShowID, AiringID: row.ID})
			unfollowed[row.ID] = !row.Followed
		}
	}
	rules, err := readDJSchedule()
	if err != nil {
		return playScheduleState{}, fmt.Errorf("could not read the DJ schedule: %w", err)
	}
	if len(rules) > 0 {
		dir, err := djSetFolder()
		if err != nil {
			return playScheduleState{}, fmt.Errorf("could not locate the DJ Set folder: %w", err)
		}
		sets, err := readSavedDJSets(dir)
		if err != nil {
			return playScheduleState{}, fmt.Errorf("could not read saved DJ Sets: %w", err)
		}
		for _, rule := range rules {
			at, ok := nextDJOccurrence(rule, midnight)
			set := slices.IndexFunc(sets, func(s savedDJSet) bool { return s.Name == rule.Set })
			if ok && at.Before(until) && set >= 0 && !at.Before(now.Truncate(time.Minute)) {
				slots = append(slots, scheduledListen{Start: at, End: at.Add(sets[set].Length), Title: sets[set].Name, Set: &sets[set]})
			}
		}
	}
	path, err := appConfigPath("schedule-blind-blocks.json")
	if err != nil {
		return playScheduleState{}, fmt.Errorf("could not locate Blind Block settings: %w", err)
	}
	blocks, err := readOptionalJSON[[]scheduleBlindBlock](path)
	if err != nil || len(blocks) > 100 {
		return playScheduleState{}, fmt.Errorf("could not read schedule-blind-blocks.json or more than 100 blocks were configured")
	}
	for i := range blocks {
		block := &blocks[i]
		start, end, active, err := blindBlockWindow(*block, midnight)
		if err != nil {
			return playScheduleState{}, fmt.Errorf("invalid Blind Block %d: %w", i+1, err)
		}
		if active && start.Before(until) && end.After(now) {
			slots = append(slots, scheduledListen{Start: start, End: end, Title: "Blind Block", Blind: block})
		}
	}
	if len(slots) == 0 {
		return playScheduleState{}, fmt.Errorf("no supported airings, saved sets, or Blind Blocks remain today")
	}
	slices.SortStableFunc(slots, func(a, b scheduledListen) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.Title, b.Title))
	})
	var music []source.MediaItem
	if slices.ContainsFunc(blocks, func(block scheduleBlindBlock) bool { return block.MusicPercent > 0 }) {
		for _, entry := range loadLocalIndex(localIndexPath()) {
			if entry.Item.Kind == source.MediaTrack && entry.Item.Ref.Source.Kind == source.KindLocal && entry.Item.Valid() {
				music = append(music, entry.Item)
			}
		}
	}
	skipped := make(map[int]bool)
	for i, slot := range slots {
		if unfollowed[slot.AiringID] {
			skipped[i] = true
		}
	}
	return playScheduleState{Policy: policy, Slots: slots, Current: -1, Until: until, BlindMusic: music, Skipped: skipped}, nil
}

func blindBlockWindow(block scheduleBlindBlock, day time.Time) (time.Time, time.Time, bool, error) {
	if block.MusicPercent < 0 || block.MusicPercent > 100 || len(block.MusicLibraries) > 100 || block.RotateMinutes < 0 || block.RotateMinutes > 180 || block.RepeatWindow < 0 || block.RepeatWindow > 30 || block.MinEnergy < 0 || block.MaxEnergy < 0 ||
		block.MinEnergy > 5 || block.MaxEnergy > 5 || block.MaxEnergy > 0 && block.MinEnergy > block.MaxEnergy {
		return time.Time{}, time.Time{}, false, fmt.Errorf("invalid rotation settings")
	}
	if !block.Start.IsZero() || !block.End.IsZero() {
		if !block.End.After(block.Start) || len(block.Weekdays) > 0 || block.From != "" || block.Until != "" {
			return time.Time{}, time.Time{}, false, fmt.Errorf("invalid dated block")
		}
		return block.Start, block.End, true, nil
	}
	selected := false
	for _, text := range block.Weekdays {
		d, ok := scheduleWeekday(text)
		if !ok {
			return time.Time{}, time.Time{}, false, fmt.Errorf("invalid weekday")
		}
		selected = selected || d == day.Weekday()
	}
	from, e1 := time.Parse("15:04", block.From)
	to, e2 := time.Parse("15:04", block.Until)
	if len(block.Weekdays) == 0 || e1 != nil || e2 != nil || !to.After(from) {
		return time.Time{}, time.Time{}, false, fmt.Errorf("invalid weekly block")
	}
	onDay := func(clock time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, day.Location())
	}
	start, end := onDay(from), onDay(to)
	return start, end, selected && start.Format("15:04") == block.From && end.Format("15:04") == block.Until, nil
}

func selectScheduleSlot(slots []scheduledListen, skipped map[int]bool, current int, now time.Time, policy scheduleTransitionPolicy) int {
	best := -1
	for i, s := range slots {
		if skipped[i] || now.Before(s.Start) || !now.Before(s.End) || s.Set != nil && i != current && now.Sub(s.Start) >= time.Minute {
			continue
		}
		if best < 0 ||
			(slots[best].Blind != nil && s.Blind == nil) ||
			(slots[best].Blind == nil) == (s.Blind == nil) && policy.preferStart(s.Start, slots[best].Start) {
			best = i
		}
	}
	return best
}

func (m model) tickPlaySchedule(now time.Time) model {
	state := &m.PlaySchedule
	if !state.Enabled || state.Paused || m.Player == nil {
		return m
	}
	if !now.Before(state.Until) {
		m = m.finishBlindStation()
		m.PlaySchedule.Enabled = false
		m = m.updateScheduleResume()
		m.PlaySchedule = playScheduleState{}
		m.ShowCalendar.Status = "Today's Play Schedule ended."
		return m
	}
	picked := selectScheduleSlot(state.Slots, state.Skipped, state.Current, now, state.Policy)
	if picked < 0 {
		state.Current = -1
		return m.finishBlindStation()
	}
	slot := state.Slots[picked]
	if state.BlindRemoteBusy && slot.Blind != nil && slot.Blind.MusicPercent > 0 &&
		slices.ContainsFunc(slot.Blind.MusicLibraries, func(id string) bool { return slices.Contains(state.BlindRemote.libraries, id) }) {
		return m
	}
	if picked == state.Current {
		if slot.Blind == nil {
			if state.Policy.Unavailable == "continue" && slot.StationID != "" &&
				m.PendingStationID != slot.StationID && m.CurrentStationID != slot.StationID &&
				slices.Contains(m.FailedStationIDs, slot.StationID) {
				return m.skipPlayScheduleSlot(picked)
			}
			return m
		}
		rotationDue := slot.Blind.RotateMinutes > 0 && now.Sub(state.LastPick) >= time.Duration(slot.Blind.RotateMinutes)*time.Minute
		musicEnded := state.BlindMedia != 0 && m.PendingEntryID == 0 && m.PlayingEntryID == 0 && now.Sub(state.LastPick) >= time.Second
		if !rotationDue && !musicEnded {
			return m
		}
	}
	state.Current, state.LastPick = picked, now
	m = m.cancelDJSetFor("Play Schedule switched to the next slot.")
	if slot.Blind == nil {
		m = m.finishBlindStation()
	}
	if slot.Set != nil {
		return m.startScheduledVibe(*slot.Set)
	}
	id := slot.StationID
	if slot.Blind != nil {
		block := slot.Blind
		if rand.IntN(100) < block.MusicPercent {
			if next, started := m.playBlindMusic(*block); started {
				return next
			}
			if block.MusicPercent == 100 {
				m.PlaybackStatus = "No playable tracks in the Blind Block."
				return m
			}
		}
		criteria := radio.Criteria{MinEnergy: block.MinEnergy, MaxEnergy: block.MaxEnergy}
		if block.Genre != "" {
			criteria.Genres = []string{block.Genre}
		}
		if block.Mood != "" {
			criteria.Moods = []string{block.Mood}
		}
		excluded := m.automaticExclusions()
		if block.Collection != "" {
			allowed, err := blindCollectionStations(block.Collection)
			if err != nil {
				m.PlaybackStatus = "Blind Block collection is unavailable."
				return m
			}
			for _, station := range radio.Stations {
				if !slices.Contains(allowed, station.ID) {
					excluded = append(excluded, station.ID)
				}
			}
		}
		station, ok := radio.Choose(criteria, m.StationHistory, radio.ChooseOptions{AllowCurrent: true, RecentLimit: block.RepeatWindow, ExcludeIDs: excluded})
		if !ok {
			m.PlaybackStatus = "No eligible station in the Blind Block."
			return m
		}
		id = station.ID
	}
	if station, ok := radio.Find(id); ok {
		m.ActiveIntent = radio.Intent{}
		next, started := m.loadStation(*station)
		if started && slot.Blind != nil {
			next.PlaySchedule.BlindStation, next.PlaySchedule.BlindMedia = station.ID, 0
		} else if !started && slot.Blind == nil && state.Policy.Unavailable == "continue" {
			next = next.skipPlayScheduleSlot(picked)
		}
		return next
	}
	m.PlaybackStatus = "The scheduled station is unavailable."
	if state.Policy.Unavailable == "continue" {
		return m.skipPlayScheduleSlot(picked)
	}
	return m
}

func blindCollectionStations(name string) ([]string, error) {
	dir, err := stationCollectionsDir()
	if err != nil {
		return nil, err
	}
	collections, err := readStationCollections(dir)
	if err != nil {
		return nil, err
	}
	for _, c := range collections {
		if c.Name == name {
			return c.IDs, nil
		}
	}
	return nil, fmt.Errorf("unknown collection")
}

func (m model) finishBlindStation() model {
	id := m.PlaySchedule.BlindStation
	media := m.PlaySchedule.BlindMedia
	m.PlaySchedule.BlindStation, m.PlaySchedule.BlindMedia = "", 0
	ownsStation := id != "" && (id == m.CurrentStationID || id == m.PendingStationID)
	ownsMedia := media != 0 && (media == m.PendingEntryID || media == m.PlayingEntryID)
	if m.Player == nil || (!ownsStation && !ownsMedia) {
		return m
	}
	if err := m.Player.Stop(); err != nil {
		m.PlaybackStatus = "Could not stop the Blind Block station."
		return m
	}
	m = m.clearLoadedPlayback()
	m.PlaybackStatus = "Blind Block finished."
	return m
}

func (m model) playBlindMusic(block scheduleBlindBlock) (model, bool) {
	state := m.PlaySchedule
	var eligible, recent []source.MediaItem
	for _, item := range blindMusicCandidates(block, state.BlindMusic) {
		if slices.Contains(state.RecentMedia, item.Ref) {
			recent = append(recent, item)
		} else {
			eligible = append(eligible, item)
		}
	}
	if len(eligible) == 0 {
		eligible = recent
	}
	// Reject stale cache entries without stalling the main tick indefinitely.
	for range min(8, len(eligible)) {
		i := rand.IntN(len(eligible))
		pick := eligible[i]
		eligible[i] = eligible[len(eligible)-1]
		eligible = eligible[:len(eligible)-1]
		next, ok := m.loadSourceMedia(pick)
		if ok {
			next.PlaySchedule.BlindStation, next.PlaySchedule.BlindMedia = "", next.PendingEntryID
			refs := append(slices.Clone(state.RecentMedia), pick.Ref)
			next.PlaySchedule.RecentMedia = refs[max(0, len(refs)-block.RepeatWindow):]
			return next, true
		}
	}
	return m, false
}

func blindMusicCandidates(block scheduleBlindBlock, items []source.MediaItem) []source.MediaItem {
	var eligible []source.MediaItem
	for _, item := range items {
		if len(block.MusicLibraries) == 0 && item.Ref.Source.Kind != source.KindLocal ||
			len(block.MusicLibraries) > 0 && !slices.Contains(block.MusicLibraries, item.Ref.Source.ID) ||
			block.Genre != "" && !blindMusicGenreMatches(block.Genre, item.Genre) {
			continue
		}
		eligible = append(eligible, item)
	}
	return eligible
}

func blindMusicGenreMatches(want, genres string) bool {
	if strings.EqualFold(want, genres) {
		return true
	}
	for genre := range strings.SplitSeq(genres, ",") {
		if strings.EqualFold(want, strings.TrimSpace(genre)) {
			return true
		}
	}
	return false
}
