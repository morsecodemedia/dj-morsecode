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
	_ "time/tzdata"

	"golang.org/x/net/html"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const kexpScheduleURL = "https://www.kexp.org/schedule/"
const kexpTimeZone = "America/Los_Angeles"

func isKEXPURL(address string) bool {
	u, err := remote.URL(address, nil)
	return err == nil && (strings.EqualFold(u.Hostname(), "kexp.org") || strings.EqualFold(u.Hostname(), "www.kexp.org"))
}

func guideScheduleURL(station radio.Station) string {
	if address := localStationSchedule(station.ID); address != "" {
		return address
	}
	if station.ScheduleURL != "" {
		return station.ScheduleURL
	}
	if isTheCurrentEndpoint(station.StreamURL) {
		return theCurrentScheduleURL
	}
	for _, provider := range broadcasterAdapters {
		if provider.matches(station.Homepage) {
			return provider.scheduleURL
		}
	}
	return ""
}

func htmlAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func htmlNodeText(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(child *html.Node) {
		if child.Type == html.TextNode {
			b.WriteString(child.Data)
		}
		for next := child.FirstChild; next != nil; next = next.NextSibling {
			visit(next)
		}
	}
	visit(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func parseKEXPClock(raw string) (int, int, error) {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	for _, layout := range []string{"3PM", "3:04PM"} {
		if value, err := time.Parse(layout, raw); err == nil {
			return value.Hour(), value.Minute(), nil
		}
	}
	return 0, 0, fmt.Errorf("invalid KEXP clock")
}

func parseKEXPSchedule(data []byte, firstDay time.Time) ([]radioProgram, error) {
	tree, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var programs []radioProgram
	day := firstDay
	seenDay := false
	lastMinute := -1
	var parseRow func(*html.Node, *radioProgram, *string)
	parseRow = func(n *html.Node, p *radioProgram, clock *string) {
		if n.Type == html.ElementNode {
			switch htmlAttr(n, "class") {
			case "ScheduleListItem-time":
				*clock = htmlNodeText(n)
			case "ScheduleListItem-title":
				p.Title = htmlNodeText(n)
			case "ScheduleListItem-host":
				p.Presenter = htmlNodeText(n)
				p.Description = p.Presenter
			}
			if n.Data == "a" && p.ShowID == "" {
				address, err := url.Parse(htmlAttr(n, "href"))
				if err == nil && (address.Host == "" || isKEXPURL(address.String())) && strings.HasPrefix(address.Path, "/shows/") {
					p.ShowID = strings.TrimRight(address.Path, "/")
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			parseRow(child, p, clock)
		}
	}
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && htmlAttr(n, "id") == "weekday-header" {
			seenDay = strings.EqualFold(htmlNodeText(n), firstDay.Weekday().String())
		}
		if n.Type == html.ElementNode && htmlAttr(n, "class") == "ScheduleListItem" {
			var p radioProgram
			var raw string
			parseRow(n, &p, &raw)
			start, end, ok := strings.Cut(raw, "-")
			h1, m1, e1 := parseKEXPClock(start)
			h2, m2, e2 := parseKEXPClock(end)
			if !ok || e1 != nil || e2 != nil || p.Title == "" {
				return
			}
			minute := 60*h1 + m1
			if minute < lastMinute {
				day = day.AddDate(0, 0, 1)
			}
			lastMinute = minute
			p.Start = time.Date(day.Year(), day.Month(), day.Day(), h1, m1, 0, 0, day.Location())
			stopDay := day
			if 60*h2+m2 <= minute {
				stopDay = day.AddDate(0, 0, 1)
			}
			p.End = time.Date(stopDay.Year(), stopDay.Month(), stopDay.Day(), h2, m2, 0, 0, day.Location())
			programs = append(programs, p)
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(tree)
	if !seenDay || len(programs) == 0 {
		return nil, fmt.Errorf("KEXP did not publish the expected weekday schedule")
	}
	return programs, nil
}

func readKEXPSchedule(ctx context.Context, now time.Time, week ...bool) (stationSchedule, error) {
	location, err := time.LoadLocation(kexpTimeZone)
	if err != nil {
		return stationSchedule{}, err
	}
	now = now.In(location)
	schedule := stationSchedule{TimeZone: kexpTimeZone, Publisher: "KEXP weekly schedule"}
	client := remote.Client(6*time.Second, "")
	defer client.CloseIdleConnections()
	offsets := []int{-1, 0, 1}
	if len(week) > 0 && week[0] {
		offsets = []int{-1, 0, 1, 2, 3, 4, 5}
	}
	type result struct {
		offset   int
		programs []radioProgram
		modified time.Time
		err      error
	}
	results := make(chan result, len(offsets))
	for _, offset := range offsets {
		go func() {
			day := now.AddDate(0, 0, offset)
			programs, modified, err := fetchKEXPDay(ctx, client, day)
			if err == nil && len(week) > 0 && week[0] && (offset == -1 || offset == 0) {
				for _, program := range slices.Clone(programs) {
					program.Start = program.Start.AddDate(0, 0, 7)
					program.End = program.End.AddDate(0, 0, 7)
					programs = append(programs, program)
				}
			}
			results <- result{offset, programs, modified, err}
		}()
	}
	var currentErr error
	for range offsets {
		reply := <-results
		if reply.offset == 0 {
			schedule.UpdatedAt, currentErr = reply.modified, reply.err
		}
		schedule.Programs = append(schedule.Programs, reply.programs...)
	}
	if currentErr != nil {
		return stationSchedule{}, currentErr
	}
	return normalizeStationSchedule(schedule)
}

func fetchKEXPDay(ctx context.Context, client *http.Client, day time.Time) ([]radioProgram, time.Time, error) {
	address := kexpScheduleURL + "?day=" + url.QueryEscape(strings.ToLower(day.Weekday().String()))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, time.Time{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("KEXP schedule unavailable")
	}
	defer res.Body.Close()
	if age, _ := strconv.Atoi(res.Header.Get("Age")); age > 24*60*60 {
		return nil, time.Time{}, fmt.Errorf("KEXP schedule cache is older than one day")
	}
	data, err := remote.ReadLimit(res.Body, 1<<20)
	if err != nil || res.StatusCode != http.StatusOK {
		return nil, time.Time{}, fmt.Errorf("KEXP schedule unavailable")
	}
	programs, err := parseKEXPSchedule(data, day)
	modified, _ := http.ParseTime(res.Header.Get("Last-Modified"))
	return programs, modified, err
}
