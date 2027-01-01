package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"golang.org/x/net/html"
)

const theCurrentScheduleURL = "https://www.thecurrent.org/schedule/the-current"
const theCurrentTimeZone = "America/Chicago"

func isTheCurrentSchedule(address string) bool {
	u, err := remote.URL(address, nil)
	return err == nil && (u.Hostname() == "www.thecurrent.org" || u.Hostname() == "thecurrent.org") &&
		strings.TrimSuffix(u.Path, "/") == "/schedule/the-current"
}

func isTheCurrentEndpoint(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.User == nil && u.Port() == "" && u.RawQuery == "" &&
		(u.Scheme == "http" || u.Scheme == "https") &&
		strings.EqualFold(u.Hostname(), "current.stream.publicradio.org") &&
		(u.Path == "/current.mp3" || u.Path == "/current.aac")
}

func fetchTheCurrentPage(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("The Current schedule unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("The Current schedule returned HTTP %d", resp.StatusCode)
	}
	return remote.ReadLimit(resp.Body, 1<<20)
}

// The publisher embeds schedule and playlist data as serialized JSON in its
// public schedule page. Decode that data without executing page scripts.
func visitTheCurrentData(page []byte, visit func(map[string]any)) {
	tokenizer := html.NewTokenizer(bytes.NewReader(page))
	var script bool
	for token := tokenizer.Next(); token != html.ErrorToken; token = tokenizer.Next() {
		switch token {
		case html.StartTagToken, html.EndTagToken:
			name, _ := tokenizer.TagName()
			if bytes.Equal(name, []byte("script")) {
				script = token == html.StartTagToken
			}
		case html.TextToken:
			if !script {
				continue
			}
			payload, ok := strings.CutPrefix(strings.TrimSpace(string(tokenizer.Raw())), "self.__next_f.push(")
			if !ok {
				continue
			}
			payload = strings.TrimSuffix(strings.TrimSuffix(payload, ";"), ")")
			var chunk []json.RawMessage
			if json.Unmarshal([]byte(payload), &chunk) != nil || len(chunk) != 2 || string(chunk[0]) != "1" {
				continue
			}
			var rows string
			if json.Unmarshal(chunk[1], &rows) != nil {
				continue
			}
			for line := range strings.SplitSeq(rows, "\n") {
				_, encoded, ok := strings.Cut(line, ":")
				if !ok || (!strings.Contains(encoded, `"showName"`) && !strings.Contains(encoded, `"played_at"`)) {
					continue
				}
				decoder := json.NewDecoder(strings.NewReader(encoded))
				decoder.UseNumber()
				var root any
				if decoder.Decode(&root) == nil && decoder.Decode(new(any)) == io.EOF {
					walkTheCurrentData(root, 0, visit)
				}
			}
		}
	}
}

func walkTheCurrentData(value any, depth int, visit func(map[string]any)) {
	if depth > 32 {
		return
	}
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			walkTheCurrentData(item, depth+1, visit)
		}
	case map[string]any:
		visit(typed)
		for _, item := range typed {
			walkTheCurrentData(item, depth+1, visit)
		}
	}
}

func currentText(row map[string]any, key string) string {
	value, _ := row[key].(string)
	return strings.TrimSpace(value)
}

func currentTime(row map[string]any, key string) time.Time {
	value, _ := time.Parse(time.RFC3339Nano, currentText(row, key))
	return value
}

func parseTheCurrentSchedule(page []byte, day time.Time) []radioProgram {
	var programs []radioProgram
	seen := make(map[string]bool)
	visitTheCurrentData(page, func(row map[string]any) {
		title, start, end := currentText(row, "showName"), currentTime(row, "startTime"), currentTime(row, "endTime")
		id, _ := row["id"].(json.Number)
		n, err := strconv.ParseInt(string(id), 10, 64)
		if title == "" || start.IsZero() || !end.After(start) || end.Sub(start) > 24*time.Hour ||
			start.In(day.Location()).Format(time.DateOnly) != day.Format(time.DateOnly) || err != nil || n <= 0 || seen[string(id)] {
			return
		}
		seen[string(id)] = true
		programs = append(programs, radioProgram{Title: title, Presenter: currentText(row, "hostName"), AiringID: "the-current-" + string(id),
			Start: start, End: end, PublisherDated: true})
	})
	return programs
}

func readTheCurrentSchedule(ctx context.Context, now time.Time, week ...bool) (stationSchedule, error) {
	loc, err := time.LoadLocation(theCurrentTimeZone)
	if err != nil {
		return stationSchedule{}, err
	}
	base := remote.Client(6*time.Second, "")
	defer base.CloseIdleConnections()
	client := remote.WithBudget(base, "the-current-schedule")
	day := now.In(loc)
	page, err := fetchTheCurrentPage(ctx, client, theCurrentScheduleURL)
	if err != nil {
		return stationSchedule{}, err
	}
	programs := parseTheCurrentSchedule(page, day)
	if len(programs) == 0 {
		return stationSchedule{}, fmt.Errorf("The Current did not publish dated programs for today")
	}
	if len(week) > 0 && week[0] {
		yesterday := day.AddDate(0, 0, -1)
		if page, err := fetchTheCurrentPage(ctx, client, theCurrentScheduleURL+"/"+yesterday.Format(time.DateOnly)); err == nil {
			programs = append(programs, parseTheCurrentSchedule(page, yesterday)...)
		}
	}
	return normalizeStationSchedule(stationSchedule{Publisher: "The Current schedule", TimeZone: loc.String(), Programs: programs})
}

func readTheCurrentRadioPlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	page, err := fetchTheCurrentPage(ctx, client, address)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	return matchTheCurrentPlay(page, item, now)
}

func matchTheCurrentPlay(page []byte, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	match := publisherRadioPlay{Rejection: "different recording"}
	repeated := false
	visitTheCurrentData(page, func(row map[string]any) {
		if currentText(row, "song_type") != "PopularSong" {
			return
		}
		artist, title := currentText(row, "artist"), currentText(row, "title")
		if !item.SameTrackIdentity(metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: artist, Title: title}) {
			return
		}
		album := currentText(row, "album")
		if album != "" && item.Album != "" && !strings.EqualFold(album, item.Album) {
			return
		}
		at := currentTime(row, "played_at")
		if age := now.Sub(at); age < -15*time.Second || age > 12*time.Minute {
			return
		}
		end := currentTime(row, "ended_at")
		if !end.After(at) {
			minutes, seconds, ok := strings.Cut(currentText(row, "duration"), ":")
			m, em := strconv.Atoi(minutes)
			s, es := strconv.Atoi(seconds)
			if ok && em == nil && es == nil && m >= 0 && m <= 12 && s >= 0 && s < 60 {
				end = at.Add(time.Duration(m*60+s) * time.Second)
			}
		}
		if !end.After(at) || now.After(end.Add(30*time.Second)) {
			return
		}
		if !match.Airdate.IsZero() && !match.Airdate.Equal(at) {
			repeated = true
			return
		}
		match = publisherRadioPlay{Artist: artist, Song: title, Album: album, Airdate: at, EndsAt: end, Publisher: "The Current schedule playlist"}
	})
	if repeated {
		return publisherRadioPlay{Rejection: "repeated airing"}, false
	}
	return match, !match.Airdate.IsZero()
}
