package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"golang.org/x/net/html"
)

const wwozScheduleURL = "https://www.wwoz.org/schedule"

func isWWOZURL(address string) bool {
	u, err := remote.URL(address, nil)
	return err == nil && (u.Hostname() == "www.wwoz.org" || u.Hostname() == "wwoz.org")
}

func readWWOZSchedule(ctx context.Context, now time.Time, week ...bool) (stationSchedule, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wwozScheduleURL, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	client := remote.Client(8*time.Second, "")
	defer client.CloseIdleConnections()
	response, err := client.Do(req)
	if err != nil {
		return stationSchedule{}, fmt.Errorf("WWOZ schedule unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return stationSchedule{}, fmt.Errorf("WWOZ schedule returned HTTP %d", response.StatusCode)
	}
	if age, _ := strconv.Atoi(response.Header.Get("Age")); age > 24*60*60 {
		return stationSchedule{}, fmt.Errorf("WWOZ schedule cache is older than one day")
	}
	data, err := remote.ReadLimit(response.Body, 1<<20)
	if err != nil {
		return stationSchedule{}, err
	}
	schedule, err := parseWWOZSchedule(data, now, len(week) > 0 && week[0])
	schedule.UpdatedAt, _ = http.ParseTime(response.Header.Get("Last-Modified"))
	return schedule, err
}

func parseWWOZSchedule(data []byte, now time.Time, week bool) (stationSchedule, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return stationSchedule{}, err
	}
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		return stationSchedule{}, err
	}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	nextMonday := monday.AddDate(0, 0, 7)
	horizon := today.AddDate(0, 0, 2)
	result := stationSchedule{Publisher: "WWOZ program schedule", TimeZone: loc.String()}
	publishedDates := make(map[time.Time]bool)
	for grid := range doc.Descendants() {
		if htmlAttr(grid, "id") != "schedule-week" {
			continue
		}
		for entry := range grid.Descendants() {
			if entry.Type != html.ElementNode || entry.Data != "li" || !slices.Contains(strings.Fields(htmlAttr(entry, "class")), "list-group-item") {
				continue
			}
			var p radioProgram
			var rawDate, first, last string
			for field := range entry.Descendants() {
				switch htmlAttr(field, "data-bind") {
				case "title-link":
					p.Title = htmlNodeText(field)
					if link, err := url.Parse(htmlAttr(field, "href")); err == nil &&
						(link.Host == "" || isWWOZURL(link.String())) && strings.HasPrefix(link.Path, "/programs/") {
						p.ShowID = strings.TrimRight(link.Path, "/")
					}
				case "formatted-date":
					rawDate = htmlNodeText(field)
				case "start-time":
					first = htmlNodeText(field)
				case "finish-time":
					last = htmlNodeText(field)
				}
			}
			day, ok := wwozShowDate(rawDate, loc)
			if !ok || day.Before(monday) || !day.Before(nextMonday) {
				continue
			}
			publishedDates[day] = true
			begin, beginOK := wfmuClock(first)
			end, endOK := wfmuClock(last)
			if !beginOK || !endOK || begin == end || p.Title == "" {
				continue
			}
			endDay := day
			if end < begin {
				endDay = day.AddDate(0, 0, 1)
			}
			p.Start = wwozWallTime(day, begin)
			p.End = wwozWallTime(endDay, end)
			if p.Start.IsZero() || p.End.IsZero() || !p.End.After(p.Start) ||
				!week && (!p.End.After(now) || !p.Start.Before(horizon)) {
				continue
			}
			p.PublisherDated = true
			result.Programs = append(result.Programs, p)
		}
		break
	}
	if len(publishedDates) != 7 || len(result.Programs) == 0 {
		return stationSchedule{}, fmt.Errorf("WWOZ did not publish usable programs for the current week")
	}
	return normalizeStationSchedule(result)
}

func wwozShowDate(raw string, loc *time.Location) (time.Time, bool) {
	parts := strings.Fields(raw)
	if len(parts) != 4 {
		return time.Time{}, false
	}
	day := strings.TrimRight(strings.TrimSuffix(parts[2], ","), "stndrh")
	date, err := time.ParseInLocation("Jan 2 2006", parts[1]+" "+day+" "+parts[3], loc)
	return date, err == nil && date.Weekday().String() == parts[0]
}

func wwozWallTime(day time.Time, minutes int) time.Time {
	at := time.Date(day.Year(), day.Month(), day.Day(), minutes/60, minutes%60, 0, 0, day.Location())
	if at.Hour()*60+at.Minute() != minutes {
		return time.Time{}
	}
	return at
}
