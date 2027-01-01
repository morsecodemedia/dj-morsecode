package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"golang.org/x/net/html"
)

const kutxScheduleURL = "https://kutx.org/program-schedule/"

func isKUTXURL(address string) bool {
	u, err := remote.URL(address, nil)
	return err == nil && (strings.EqualFold(u.Hostname(), "kutx.org") || strings.EqualFold(u.Hostname(), "www.kutx.org"))
}

type broadcasterAdapter struct {
	scheduleURL string
	matches     func(string) bool
	read        func(context.Context, time.Time, ...bool) (stationSchedule, error)
}

var broadcasterAdapters = []broadcasterAdapter{
	{kexpScheduleURL, isKEXPURL, readKEXPSchedule},
	{kutxScheduleURL, isKUTXURL, readKUTXSchedule},
	{wfmuScheduleURL, isWFMUURL, readWFMUSchedule},
	{wwozScheduleURL, isWWOZURL, readWWOZSchedule},
	{theCurrentScheduleURL, isTheCurrentSchedule, readTheCurrentSchedule},
}

func scheduleAdapter(address string) *broadcasterAdapter {
	path, err := url.Parse(address)
	if err != nil {
		return nil
	}
	for i := range broadcasterAdapters {
		a := &broadcasterAdapters[i]
		publisher, _ := url.Parse(a.scheduleURL)
		if a.matches(address) && strings.TrimSuffix(publisher.Path, "/") == strings.TrimSuffix(path.Path, "/") {
			return a
		}
	}
	return nil
}

func readKUTXSchedule(ctx context.Context, now time.Time, week ...bool) (stationSchedule, error) {
	client := remote.Client(8*time.Second, "")
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, kutxScheduleURL, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	response, err := client.Do(req)
	if err != nil {
		return stationSchedule{}, fmt.Errorf("KUTX schedule unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return stationSchedule{}, fmt.Errorf("KUTX schedule returned HTTP %d", response.StatusCode)
	}
	if age, _ := strconv.Atoi(response.Header.Get("Age")); age > 24*60*60 {
		return stationSchedule{}, fmt.Errorf("KUTX schedule cache is older than one day")
	}
	data, err := remote.ReadLimit(response.Body, 2<<20)
	if err != nil {
		return stationSchedule{}, err
	}
	days := 1
	if len(week) > 0 && week[0] {
		days = 7
	}
	result, err := parseKUTXSchedule(data, now, days)
	result.UpdatedAt, _ = http.ParseTime(response.Header.Get("Last-Modified"))
	return result, err
}

func parseKUTXSchedule(data []byte, now time.Time, days int) (stationSchedule, error) {
	tree, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return stationSchedule{}, err
	}
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		return stationSchedule{}, err
	}
	now = now.In(loc)
	result := stationSchedule{TimeZone: loc.String(), Publisher: "KUTX weekly schedule"}
	grids := make(map[string]*html.Node)
	walkScheduleHTML(tree, func(node *html.Node) {
		if htmlAttr(node, "class") == "kutx-weekday-container" {
			grids[htmlAttr(node, "id")] = node
		}
	})
	if len(grids) != 7 {
		return stationSchedule{}, fmt.Errorf("KUTX did not publish a complete weekly grid")
	}
	for offset := -1; offset <= days; offset++ {
		day := now.AddDate(0, 0, offset)
		grid := grids["kutx-"+strings.ToLower(day.Weekday().String())]
		walkScheduleHTML(grid, func(node *html.Node) {
			if htmlAttr(node, "class") != "kutx-schedule-list-item" {
				return
			}
			var clock string
			var program radioProgram
			walkScheduleHTML(node, func(child *html.Node) {
				switch htmlAttr(child, "class") {
				case "kutx-schedule-list-time":
					clock = htmlNodeText(child)
				case "kutx-schedule-list-title":
					program.Title = htmlNodeText(child)
				case "kutx-schedule-list-desc":
					program.Description = htmlNodeText(child)
				case "kutx-schedule-list-host":
					program.Presenter = htmlNodeText(child)
				}
			})
			start, end, ok := strings.Cut(clock, "-")
			h1, m1, e1 := parseKEXPClock(strings.ReplaceAll(strings.TrimSpace(start), " ", ""))
			h2, m2, e2 := parseKEXPClock(strings.ReplaceAll(strings.TrimSpace(end), " ", ""))
			if !ok || e1 != nil || e2 != nil || program.Title == "" {
				return
			}
			program.Start = time.Date(day.Year(), day.Month(), day.Day(), h1, m1, 0, 0, loc)
			program.End = time.Date(day.Year(), day.Month(), day.Day(), h2, m2, 0, 0, loc)
			if !program.End.After(program.Start) {
				program.End = program.End.AddDate(0, 0, 1)
			}
			result.Programs = append(result.Programs, program)
		})
	}
	if len(result.Programs) == 0 {
		return stationSchedule{}, fmt.Errorf("no usable KUTX programs found")
	}
	return normalizeStationSchedule(result)
}

func walkScheduleHTML(node *html.Node, visit func(*html.Node)) {
	if node == nil {
		return
	}
	visit(node)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walkScheduleHTML(child, visit)
	}
}
