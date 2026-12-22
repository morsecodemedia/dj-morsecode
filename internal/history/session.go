package history

import "time"

type SessionSummary struct {
	ID                      string
	First, Last             time.Time
	Stations, Tracks, Media int
}

func Summarize(entries []Entry) []SessionSummary {
	var summaries []SessionSummary
	indexes := make(map[string]int)
	for _, entry := range entries {
		if entry.SessionID == "" {
			continue
		}
		index, ok := indexes[entry.SessionID]
		if !ok {
			index = len(summaries)
			indexes[entry.SessionID] = index
			summaries = append(summaries, SessionSummary{ID: entry.SessionID, First: entry.PlayedAt})
		}
		summary := &summaries[index]
		summary.Last = entry.PlayedAt
		switch entry.Kind {
		case KindStation:
			summary.Stations++
		case KindTrack:
			summary.Tracks++
		case KindMedia:
			summary.Media++
		}
	}
	return summaries
}
