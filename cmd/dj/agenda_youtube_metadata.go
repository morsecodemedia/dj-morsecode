package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const agendaVideoKeyEnv = "DJ_MORSECODE_YOUTUBE_API_KEY"
const agendaVideoCacheFile = "show-agenda-youtube-metadata.json"
const agendaVideoRefreshInterval = 30 * time.Minute

type agendaVideoMetadata struct {
	ScheduledStart, ScheduledEnd time.Time
	ActualStart, ActualEnd       time.Time
	Status                       string
	Checked                      time.Time
}

func readAgendaVideoCache() map[string]agendaVideoMetadata {
	path, err := appConfigPath(agendaVideoCacheFile)
	if err != nil {
		return nil
	}
	cache, _ := readOfflineAuditFile[map[string]agendaVideoMetadata](path, 1<<20)
	return cache
}

func projectAgendaVideo(id string, event agendaYouTubeEvent, data agendaVideoMetadata, now time.Time) agendaEntry {
	row := agendaEntry{Kind: "youtube", Title: event.Title, Source: event.Host, Presenter: event.Host, Series: id, ID: id, Start: event.Start, End: event.End, VideoStatus: "saved time"}
	if data.Checked.IsZero() || now.Sub(data.Checked) > 24*time.Hour {
		return row
	}
	row.VideoStatus = data.Status
	start := data.ScheduledStart
	if !data.ActualStart.IsZero() {
		start = data.ActualStart
	}
	if start.IsZero() {
		return row
	}
	end := data.ScheduledEnd
	if !data.ActualEnd.IsZero() {
		end = data.ActualEnd
	}
	if !end.After(start) {
		end = start.Add(event.End.Sub(event.Start))
	}
	if data.Status == "live" && !end.After(now) {
		end = now.Add(time.Minute)
	}
	row.Start, row.End = start, end
	if !start.Equal(event.Start) {
		row.OriginalStart = event.Start
		if row.VideoStatus == "upcoming" {
			row.VideoStatus = "rescheduled"
		}
	}
	return row
}

func syncAgendaVideos(ctx context.Context, key string, now time.Time, force bool) error {
	path, err := appConfigPath(agendaYouTubeFile)
	if err != nil {
		return err
	}
	events, err := readOptionalJSON[map[string]agendaYouTubeEvent](path)
	if err != nil {
		return err
	}
	cachePath, err := appConfigPath(agendaVideoCacheFile)
	if err != nil {
		return err
	}
	prior := readAgendaVideoCache()
	var ids []string
	for _, id := range slices.Sorted(maps.Keys(events)) {
		event := events[id]
		projected := projectAgendaVideo(id, event, prior[id], now)
		inRange := func(start, end time.Time) bool {
			return end.After(now.AddDate(0, 0, -1)) && start.Before(now.AddDate(0, 0, 31))
		}
		if agendaVideoID.MatchString(id) && (force ||
			(inRange(event.Start, event.End) || inRange(projected.Start, projected.End)) &&
				(prior[id].Checked.IsZero() || now.Sub(prior[id].Checked) >= agendaVideoRefreshInterval)) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	client := remote.WithBudget(remote.Client(6*time.Second, ""), "youtube-agenda")
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer client.CloseIdleConnections()
	updates := make(map[string]agendaVideoMetadata)
	for batch := range slices.Chunk(ids, 50) {
		rows, err := fetchAgendaVideoBatch(ctx, client, key, batch, now)
		if err != nil {
			return err
		}
		maps.Copy(updates, rows)
	}
	return withStateLock(cachePath, func() error {
		latest := readAgendaVideoCache()
		next := make(map[string]agendaVideoMetadata, len(events))
		for id := range events {
			row := latest[id]
			if update, ok := updates[id]; ok && !update.Checked.Before(row.Checked) {
				row = update
			}
			if !row.Checked.IsZero() && now.Sub(row.Checked) <= 24*time.Hour {
				next[id] = row
			}
		}
		return saveStateJSON(cachePath, next)
	})
}

func fetchAgendaVideoBatch(ctx context.Context, client *http.Client, key string, ids []string, now time.Time) (map[string]agendaVideoMetadata, error) {
	query := url.Values{
		"part":   {"liveStreamingDetails,snippet"},
		"fields": {"items(id,snippet(liveBroadcastContent),liveStreamingDetails(scheduledStartTime,scheduledEndTime,actualStartTime,actualEndTime))"},
		"id":     {strings.Join(ids, ",")},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://youtube.googleapis.com/youtube/v3/videos?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Goog-Api-Key", key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("YouTube metadata request could not complete")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("YouTube metadata returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Items []struct {
			ID                   string
			Snippet              struct{ LiveBroadcastContent string }
			LiveStreamingDetails struct {
				ScheduledStartTime, ScheduledEndTime time.Time
				ActualStartTime, ActualEndTime       time.Time
			}
		}
	}
	body, err := remote.ReadLimit(resp.Body, 256<<10)
	if err != nil || json.Unmarshal(body, &result) != nil || result.Items == nil {
		return nil, fmt.Errorf("YouTube metadata response was invalid")
	}
	rows := make(map[string]agendaVideoMetadata, len(ids))
	for _, id := range ids {
		rows[id] = agendaVideoMetadata{Status: "unavailable", Checked: now}
	}
	for _, item := range result.Items {
		if _, ok := rows[item.ID]; !ok {
			continue
		}
		d := item.LiveStreamingDetails
		status := "unavailable"
		switch {
		case !d.ActualEndTime.IsZero():
			status = "ended"
		case item.Snippet.LiveBroadcastContent == "live":
			status = "live"
		case item.Snippet.LiveBroadcastContent == "upcoming":
			status = "upcoming"
		default:
			continue
		}
		rows[item.ID] = agendaVideoMetadata{d.ScheduledStartTime, d.ScheduledEndTime, d.ActualStartTime, d.ActualEndTime, status, now}
	}
	return rows, nil
}

func refreshAgendaYouTube(now time.Time) error {
	key := strings.TrimSpace(os.Getenv(agendaVideoKeyEnv))
	if key == "" {
		return fmt.Errorf("set %s to refresh saved YouTube events", agendaVideoKeyEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return syncAgendaVideos(ctx, key, now, true)
}
