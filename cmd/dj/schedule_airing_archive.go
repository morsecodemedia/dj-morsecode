package main

import (
	"cmp"
	"maps"
	"os"
	"slices"
	"time"
)

const airingArchiveDays = 90
const airingArchiveLimit = 2048
const airingArchiveMaxBytes = 8 << 20

type archivedPublisherAiring struct {
	Checked time.Time
	Program radioProgram
}

func retainPublisherAirings(path string, now time.Time, snapshots ...cachedRadioSchedule) error {
	prior, err := readOfflineAuditFile[[]archivedPublisherAiring](path, airingArchiveMaxBytes)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	cutoff := now.AddDate(0, 0, -airingArchiveDays)
	rows := make(map[radioProgram]time.Time)
	add := func(p radioProgram, checked time.Time) {
		moved := !p.OriginalStart.IsZero() && !p.OriginalStart.Equal(p.Start)
		if checked.IsZero() || !p.PublisherDated || p.Start.IsZero() || !p.End.After(p.Start) ||
			!p.End.After(cutoff) || p.Start.After(now) && !moved ||
			checked.Before(p.End) && !p.Cancelled && !moved ||
			len(p.Title)+len(p.AiringID)+len(p.ShowID) > 448 {
			return
		}
		// Retain only the publisher evidence used by the history matcher.
		key := radioProgram{Title: p.Title, AiringID: p.AiringID, ShowID: p.ShowID, Start: p.Start.UTC(),
			End: p.End.UTC(), OriginalStart: p.OriginalStart.UTC(), Cancelled: p.Cancelled, PublisherDated: true}
		previous := rows[key]
		if previous.IsZero() || previous.Before(p.End) && !checked.Before(p.End) {
			rows[key] = checked.UTC()
		}
	}
	for _, row := range prior {
		add(row.Program, row.Checked)
	}
	for _, snapshot := range snapshots {
		for _, program := range snapshot.Data.Programs {
			add(program, snapshot.Checked)
		}
	}
	if len(prior) == 0 && len(rows) == 0 {
		return nil
	}
	keys := slices.SortedFunc(maps.Keys(rows), func(a, b radioProgram) int {
		order := cmp.Or(b.End.Compare(a.End), b.Start.Compare(a.Start), cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.AiringID, b.AiringID), cmp.Compare(a.ShowID, b.ShowID), a.OriginalStart.Compare(b.OriginalStart))
		if order != 0 || a.Cancelled == b.Cancelled {
			return order
		}
		if a.Cancelled {
			return -1
		}
		return 1
	})
	if len(keys) > airingArchiveLimit {
		// Drop intervals crossing the capacity boundary as a group, so
		// eviction cannot turn conflicting evidence into a positive match.
		boundary := keys[airingArchiveLimit].End
		for _, discarded := range keys[airingArchiveLimit:] {
			if !discarded.OriginalStart.IsZero() {
				originalEnd := discarded.OriginalStart.Add(discarded.End.Sub(discarded.Start))
				if originalEnd.After(boundary) {
					boundary = originalEnd
				}
			}
		}
		keys = slices.DeleteFunc(keys[:airingArchiveLimit], func(p radioProgram) bool {
			return p.Start.Before(boundary)
		})
	}
	next := make([]archivedPublisherAiring, 0, len(keys))
	for _, p := range keys {
		next = append(next, archivedPublisherAiring{Checked: rows[p], Program: p})
	}
	if slices.Equal(prior, next) {
		return nil
	}
	return saveStateJSON(path, next)
}

func readArchivedPublisherAirings(path string, from, to, now time.Time) []cachedRadioSchedule {
	rows, _ := readOfflineAuditFile[[]archivedPublisherAiring](path, airingArchiveMaxBytes)
	if cutoff := now.AddDate(0, 0, -airingArchiveDays); from.Before(cutoff) {
		from = cutoff
	}
	if !to.After(from) {
		return nil
	}
	grouped := make(map[time.Time][]radioProgram)
	for _, row := range rows[:min(len(rows), airingArchiveLimit)] {
		p := row.Program
		actual := p.End.After(from) && p.Start.Before(to)
		original := !p.OriginalStart.IsZero() && p.OriginalStart.Before(to) && p.OriginalStart.Add(p.End.Sub(p.Start)).After(from)
		if !row.Checked.IsZero() && (actual || original) {
			grouped[row.Checked] = append(grouped[row.Checked], p)
		}
	}
	result := make([]cachedRadioSchedule, 0, len(grouped))
	for checked, programs := range grouped {
		result = append(result, cachedRadioSchedule{Checked: checked, Data: stationSchedule{Programs: programs}})
	}
	return result
}
