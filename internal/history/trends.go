package history

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type Count struct {
	Label string
	Plays int
}

type Trends struct {
	Stations    []Count
	Artists     []Count
	Discoveries int
	Tracks      int
}

func CalculateTrends(entries []Entry, from, through time.Time) Trends {
	var result Trends
	firstVisit := make(map[string]time.Time)
	stations := make(map[string]int)
	artists := make(map[string]Count)
	for _, entry := range entries {
		if entry.PlayedAt.After(through) {
			continue
		}
		within := !entry.PlayedAt.Before(from)
		switch entry.Kind {
		case KindStation:
			if first, exists := firstVisit[entry.StationID]; !exists || entry.PlayedAt.Before(first) {
				firstVisit[entry.StationID] = entry.PlayedAt
			}
			if within {
				stations[entry.StationID]++
			}
		case KindTrack:
			if within {
				result.Tracks++
				key := strings.ToLower(strings.TrimSpace(entry.Artist))
				count := artists[key]
				if count.Plays == 0 {
					count.Label = entry.Artist
				}
				count.Plays++
				artists[key] = count
			}
		}
	}
	for _, first := range firstVisit {
		if !first.Before(from) {
			result.Discoveries++
		}
	}
	for id, plays := range stations {
		result.Stations = append(result.Stations, Count{Label: id, Plays: plays})
	}
	for _, count := range artists {
		result.Artists = append(result.Artists, count)
	}
	for _, list := range [][]Count{result.Stations, result.Artists} {
		slices.SortFunc(list, func(a, b Count) int {
			if n := cmp.Compare(b.Plays, a.Plays); n != 0 {
				return n
			}
			return cmp.Compare(a.Label, b.Label)
		})
	}
	return result
}
