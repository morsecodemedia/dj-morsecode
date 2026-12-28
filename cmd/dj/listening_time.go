package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type listeningSample struct {
	At, FlushAt    time.Time
	Root           int64
	State          string
	Station        string
	Kind           string
	Program, DJSet string
}

func (m *model) measureListeningTime(snapshot playbackSnapshot, now time.Time) {
	sink := m.ObservationHistory
	if sink == nil {
		return
	}
	previous := m.ListeningSample
	current := listeningSample{At: now, FlushAt: previous.FlushAt}
	// A reviewed deletion describes a fixed journal snapshot. Keep recording
	// suspended while confirmation is on screen so this instance does not invalidate it.
	if m.HistoryPrivacy.Plan.Count > 0 || m.HistoryRetention.Review {
		m.ListeningSample = current
		return
	}
	if !sink.Paused && snapshot.Valid && m.PlayingEntryID != 0 && m.PendingEntryID == 0 &&
		(snapshot.RootID == m.PlayingEntryID || snapshot.RootID == 0 && (snapshot.IsIdle || snapshot.Paused) && m.CurrentStationID != "") {
		current.Root = m.PlayingEntryID
		current.Station = m.CurrentStationID
		if current.Station != "" && m.CompactSchedule.Station == current.Station {
			var latest time.Time
			for _, airing := range m.CompactSchedule.Programs {
				if !airing.Cancelled && !airing.Start.After(now) && airing.End.After(now) && airing.Start.After(latest) {
					current.Program = cleanStationName(airing.Title)
					latest = airing.Start
				}
			}
		}
		if m.DJSet.active() {
			current.DJSet = cleanStationName(m.DJSet.Name)
			if current.DJSet == "" {
				current.DJSet = cleanStationName(m.DJSet.Intent.Name)
			}
		}
		if current.Station == "" && m.SourceMedia.Valid() {
			switch m.SourceMedia.Kind {
			case source.MediaTrack:
				current.Kind = "Music"
			case source.MediaVideo:
				current.Kind = "Videos"
			case source.MediaEpisode:
				current.Kind = "Podcasts"
			case source.MediaAudiobook:
				current.Kind = "Audiobooks"
			}
		}
		switch {
		case snapshot.Paused:
			current.State = "paused"
		case snapshot.IsIdle:
			current.State = "buffering"
		case snapshot.Audible:
			current.State = "audible"
		}
	}
	elapsed := now.Sub(previous.At)
	if (current.Station != "" || current.Kind != "") && current.Root != 0 && current.Root == previous.Root && current.State != "" && current.State == previous.State &&
		current.Station == previous.Station && current.Kind == previous.Kind && elapsed > 0 && elapsed <= 3*time.Second {
		local := previous.At.Local()
		day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
		for start := previous.At; start.Before(now); {
			end := minTime(now, day.AddDate(0, 0, 1))
			entry := observation.ListeningTime{Day: day, StationID: current.Station, MediaKind: current.Kind, Program: previous.Program, DJSet: previous.DJSet}
			switch current.State {
			case "audible":
				entry.Audible = end.Sub(start)
			case "paused":
				entry.Paused = end.Sub(start)
			case "buffering":
				entry.Buffering = end.Sub(start)
			}
			sink.RecordListeningTime(entry)
			start, day = end, day.AddDate(0, 0, 1)
		}
	}
	if current.FlushAt.IsZero() || now.Sub(current.FlushAt) >= 30*time.Second {
		_ = sink.FlushListeningTime()
		current.FlushAt = now
	}
	m.ListeningSample = current
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (m model) listeningTimeRows(from, until time.Time) []string {
	rows := []string{"Measured listening time"}
	if m.ObservationHistory == nil {
		return append(rows, "Listening history is unavailable.")
	}
	type total struct {
		Label                     string
		Played, Paused, Buffering time.Duration
	}
	buckets := make(map[[2]string]total)
	for _, entry := range m.ObservationHistory.ListeningTimes() {
		if entry.Day.Before(from) || !entry.Day.Before(until) {
			continue
		}
		key := [2]string{entry.StationID, entry.MediaKind}
		item := buckets[key]
		item.Label = entry.MediaKind
		if entry.StationID != "" {
			item.Label = entry.StationID
			if station, ok := radio.Find(entry.StationID); ok {
				item.Label = station.Name
			}
		}
		item.Played += entry.Audible
		item.Paused += entry.Paused
		item.Buffering += entry.Buffering
		buckets[key] = item
	}
	ranked := make([]total, 0, len(buckets))
	for _, item := range buckets {
		ranked = append(ranked, item)
	}
	slices.SortFunc(ranked, func(a, b total) int {
		if order := cmp.Compare(b.Played, a.Played); order != 0 {
			return order
		}
		return cmp.Compare(a.Label, b.Label)
	})
	if len(ranked) == 0 {
		return append(rows, "No measured time in this window.")
	}
	for _, item := range ranked {
		rows = append(rows, fmt.Sprintf("%s · %s audible · %s paused · %s buffering", item.Label, item.Played.Round(time.Second), item.Paused.Round(time.Second), item.Buffering.Round(time.Second)))
	}
	return rows
}
