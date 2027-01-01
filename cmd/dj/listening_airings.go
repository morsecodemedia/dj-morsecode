package main

import (
	"cmp"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type historicalAiring struct {
	station, title string
	start, end     time.Time
}

type historicalAirings map[string][]cachedRadioSchedule

func loadHistoricalAirings(from, to, now time.Time) historicalAirings {
	result := make(historicalAirings)
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return result
	}
	for _, station := range catalog.Stations() {
		url, err := remote.URL(guideScheduleURL(station), nil)
		if err != nil {
			continue
		}
		for _, weekly := range []bool{false, true} {
			path, err := scheduleCachePath(url.String(), weekly)
			if err != nil {
				continue
			}
			result[station.ID] = append(result[station.ID], readArchivedPublisherAirings(path+".airings", from, to, now)...)
			snapshot, err := readOfflineAuditFile[cachedRadioSchedule](path, 8<<20)
			if err == nil && !snapshot.Checked.IsZero() {
				result[station.ID] = append(result[station.ID], snapshot)
			}
			if weekly {
				prior, err := readOfflineAuditFile[cachedRadioSchedule](path+".previous", 8<<20)
				if err == nil && !prior.Checked.IsZero() {
					// A superseded listing can contradict a match, but only a
					// current listing can confirm it.
					prior.Checked = time.Time{}
					result[station.ID] = append(result[station.ID], prior)
				}
			}
		}
	}
	return result
}

func (h historicalAirings) match(station string, at time.Time) (historicalAiring, bool) {
	var matched historicalAiring
	var airingID, showID string
	confirmed := false
	for _, snapshot := range h[station] {
		for _, p := range snapshot.Data.Programs {
			if !p.PublisherDated || !p.End.After(p.Start) || p.Start.IsZero() {
				continue
			}
			if !p.OriginalStart.IsZero() && !p.OriginalStart.Equal(p.Start) {
				originalEnd := p.OriginalStart.Add(p.End.Sub(p.Start))
				if !at.Before(p.OriginalStart) && at.Before(originalEnd) {
					return historicalAiring{}, false
				}
			}
			if at.Before(p.Start) || !at.Before(p.End) {
				continue
			}
			title := strings.TrimSpace(p.Title)
			if p.Cancelled || title == "" {
				return historicalAiring{}, false
			}
			candidate := historicalAiring{station: station, title: title, start: p.Start.UTC(), end: p.End.UTC()}
			if matched != (historicalAiring{}) && candidate != matched {
				return historicalAiring{}, false
			}
			if p.AiringID != "" {
				if airingID != "" && airingID != p.AiringID {
					return historicalAiring{}, false
				}
				airingID = p.AiringID
			}
			if p.ShowID != "" {
				if showID != "" && showID != p.ShowID {
					return historicalAiring{}, false
				}
				showID = p.ShowID
			}
			matched = candidate
			confirmed = confirmed || !snapshot.Checked.Before(p.End)
		}
	}
	return matched, confirmed
}

func compareHistoricalAirings(a, b historicalAiring) int {
	if order := a.start.Compare(b.start); order != 0 {
		return order
	}
	if order := cmp.Compare(a.station, b.station); order != 0 {
		return order
	}
	if order := cmp.Compare(a.title, b.title); order != 0 {
		return order
	}
	return a.end.Compare(b.end)
}
