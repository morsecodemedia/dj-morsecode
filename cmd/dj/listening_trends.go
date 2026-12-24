package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) trendsRows(now time.Time) []string {
	days := 7
	if m.TrendsMonth {
		days = 30
	}
	local := now.Local()
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	from := today.AddDate(0, 0, 1-days)
	if m.TrendsTime {
		return m.listeningTimeRows(from, now)
	}
	trends := history.CalculateTrends(m.listeningEntries(), from, now)
	rows := []string{
		fmt.Sprintf("Last %d days  •  Qualified radio tracks %d  •  New stations %d", days, trends.Tracks, trends.Discoveries),
	}
	if len(trends.Stations) > 0 {
		rows = append(rows, "Top stations by confirmed visits")
		for _, item := range trends.Stations[:min(5, len(trends.Stations))] {
			label := item.Label
			if station, ok := radio.Find(label); ok {
				label = station.Name
			}
			rows = append(rows, fmt.Sprintf("%d  %s", item.Plays, label))
		}
	}
	if len(trends.Artists) > 0 {
		rows = append(rows, "Top artists by qualified radio listens")
		for _, item := range trends.Artists[:min(5, len(trends.Artists))] {
			rows = append(rows, fmt.Sprintf("%d  %s", item.Plays, item.Label))
		}
	}
	if len(rows) == 1 {
		rows = append(rows, "No recorded radio listening in this window.")
	}
	return rows
}

func (m model) renderListeningTrends() string {
	rows := m.trendsRows(time.Now())
	offset := min(m.TrendsOffset, max(0, len(rows)-m.infoListRows()))
	return ui.RenderInfoList("LISTENING TRENDS", rows[offset:min(len(rows), offset+m.infoListRows())], m.Width, "tab 7/30 days • m counts/time • ↑/↓ scroll • esc back")
}
