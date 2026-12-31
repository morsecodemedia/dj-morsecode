package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"golang.org/x/net/html"
)

const wfmuScheduleURL = "https://www.wfmu.org/schedule"

func isWFMUURL(address string) bool {
	u, err := remote.URL(address, nil)
	return err == nil && (u.Hostname() == "www.wfmu.org" || u.Hostname() == "wfmu.org")
}

func readWFMUSchedule(ctx context.Context, now time.Time, fullWeek ...bool) (stationSchedule, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wfmuScheduleURL, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	client := remote.Client(8*time.Second, "")
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return stationSchedule{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return stationSchedule{}, fmt.Errorf("WFMU returned HTTP %d", resp.StatusCode)
	}
	data, err := remote.ReadLimit(resp.Body, 512<<10)
	if err != nil {
		return stationSchedule{}, err
	}
	days := 2
	if len(fullWeek) > 0 && fullWeek[0] {
		days = 8
	}
	return parseWFMUSchedule(data, now, days)
}

func wfmuClock(raw string) (int, bool) {
	value := strings.ToUpper(strings.TrimSpace(raw))
	switch value {
	case "MIDNIGHT":
		return 0, true
	case "NOON":
		return 720, true
	}
	for _, layout := range []string{"3 PM", "3:04 PM", "3PM", "3:04PM"} {
		if at, err := time.Parse(layout, value); err == nil {
			return at.Hour()*60 + at.Minute(), true
		}
	}
	return 0, false
}

func parseWFMUSchedule(data []byte, now time.Time, days int) (stationSchedule, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return stationSchedule{}, err
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return stationSchedule{}, err
	}
	type entry struct {
		title, id, presenter, description string
		begin, end, dayOffset             int
		cancelled                         bool
	}
	grid := make(map[time.Weekday][]entry)
	for group := range doc.Descendants() {
		if htmlAttr(group, "class") != "fullday" {
			continue
		}
		var day time.Weekday
		recognized := false
		prior, overnight := -1, 0
		for node := range group.Descendants() {
			switch htmlAttr(node, "class") {
			case "dayname":
				day, recognized = scheduleWeekday(strings.Trim(strings.TrimSpace(htmlNodeText(node)), " -"))
			case "program":
				if !recognized {
					continue
				}
				var title, clock, id, presenter, description string
				for field := range node.Descendants() {
					switch htmlAttr(field, "class") {
					case "programtitle":
						title = strings.Join(strings.Fields(htmlNodeText(field)), " ")
					case "programdj":
						presenter = htmlNodeText(field)
					case "programdescription":
						description = htmlNodeText(field)
					case "programtime":
						clock = htmlNodeText(field)
						for link := range field.Descendants() {
							if link.Data == "a" {
								id = htmlAttr(link, "name")
								break
							}
						}
					}
				}
				first, last, ok := strings.Cut(strings.NewReplacer("–", "-", "—", "-").Replace(clock), "-")
				begin, firstOK := wfmuClock(first)
				end, lastOK := wfmuClock(last)
				if !ok || !firstOK || !lastOK || title == "" || begin == end {
					continue
				}
				if prior >= 0 && prior > begin {
					overnight = 1
				}
				prior = begin
				words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) })
				cancelled := slices.Contains(words, "cancelled") || slices.Contains(words, "canceled")
				grid[day] = append(grid[day], entry{title, id, presenter, description, begin, end, overnight, cancelled})
			}
		}
	}
	if len(grid) != 7 {
		return stationSchedule{}, fmt.Errorf("WFMU did not publish a complete weekly schedule")
	}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	result := stationSchedule{Publisher: "WFMU weekly schedule", TimeZone: loc.String()}
	until := today.AddDate(0, 0, days)
	wallTime := func(day time.Time, minutes int) time.Time {
		at := time.Date(day.Year(), day.Month(), day.Day(), minutes/60, minutes%60, 0, 0, loc)
		if at.Hour()*60+at.Minute() != minutes {
			return time.Time{}
		}
		return at
	}
	for offset := -1; offset < days; offset++ {
		day := today.AddDate(0, 0, offset)
		for _, show := range grid[day.Weekday()] {
			startDay := day.AddDate(0, 0, show.dayOffset)
			endDay := startDay
			if show.end < show.begin {
				endDay = endDay.AddDate(0, 0, 1)
			}
			start, end := wallTime(startDay, show.begin), wallTime(endDay, show.end)
			if start.IsZero() || end.IsZero() || !end.After(start) || !end.After(now) || !start.Before(until) {
				continue
			}
			result.Programs = append(result.Programs, radioProgram{
				Title: show.title, ShowID: show.id, Presenter: show.presenter, Description: show.description,
				Cancelled: show.cancelled, Start: start, End: end,
			})
		}
	}
	slices.SortStableFunc(result.Programs, func(a, b radioProgram) int { return a.Start.Compare(b.Start) })
	return result, nil
}
