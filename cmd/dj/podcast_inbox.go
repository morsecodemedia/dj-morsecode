package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type inboxFilter struct {
	Show, Status, Age int
	Selected          map[string]bool
}

var inboxStatuses = []string{"Unfinished", "All statuses", "Unplayed", "In progress", "Finished"}
var inboxAges = []int{0, 7, 30, 90}

func (m model) inboxShow() string {
	i := m.Podcasts.Inbox.Show
	if i == 0 || i > len(m.PodcastSubscriptions) {
		return "All shows"
	}
	return m.PodcastSubscriptions[i-1].Title
}

func (v inboxFilter) acceptsStatus(status episodeStatus) bool {
	switch v.Status {
	case 0:
		return status != episodeFinished
	case 2:
		return status == episodeUnplayed
	case 3:
		return status == episodeStarted
	case 4:
		return status == episodeFinished
	}
	return true
}

func (m model) inboxEpisodes(now time.Time) []source.MediaItem {
	filter := m.Podcasts.Inbox
	var items []source.MediaItem
	cutoff := now.AddDate(0, 0, -inboxAges[filter.Age])
	for i, sub := range m.PodcastSubscriptions {
		if filter.Show != 0 && filter.Show != i+1 {
			continue
		}
		for _, item := range m.EpisodeCache[sub.URL].Episodes {
			if item.PublishedAt.IsZero() || !filter.acceptsStatus(m.episodeState(item)) || filter.Age > 0 && item.PublishedAt.Before(cutoff) {
				continue
			}
			items = append(items, item)
		}
	}
	slices.SortStableFunc(items, func(a, b source.MediaItem) int { return b.PublishedAt.Compare(a.PublishedAt) })
	return items[:min(len(items), 100)]
}

func (m model) inboxAction(key string, episodes []source.MediaItem, index int) (tea.Model, tea.Cmd, bool) {
	v := &m.Podcasts
	f := &v.Inbox
	if !v.New || v.DownloadCancel != nil {
		return m, nil, false
	}
	switch key {
	case "tab", "v", "t":
		switch key {
		case "tab":
			f.Show = (f.Show + 1) % (len(m.PodcastSubscriptions) + 1)
		case "v":
			f.Status = (f.Status + 1) % len(inboxStatuses)
		case "t":
			f.Age = (f.Age + 1) % len(inboxAges)
		}
		v.Index, f.Selected = 0, nil
	case " ":
		if len(episodes) > 0 {
			if f.Selected == nil {
				f.Selected = make(map[string]bool)
			}
			id := progressKey(episodes[index])
			if f.Selected[id] {
				delete(f.Selected, id)
			} else {
				f.Selected[id] = true
			}
		}
	case "M", "A", "S":
		items := slices.DeleteFunc(slices.Clone(episodes), func(item source.MediaItem) bool { return !f.Selected[progressKey(item)] })
		if len(items) == 0 {
			v.Status = "Select episodes with Space."
			break
		}
		switch key {
		case "M":
			records := maps.Clone(m.EpisodeRecords)
			if records == nil {
				records = make(map[string]episodeRecord)
			}
			now := time.Now()
			for _, item := range items {
				records[progressKey(item)] = episodeRecord{Item: item, Status: episodeFinished, Updated: now}
			}
			if m.EpisodeStatusPath != "" {
				if err := saveStateJSON(m.EpisodeStatusPath, records); err != nil {
					v.Status = err.Error()
					break
				}
			}
			m.EpisodeRecords = records
			v.Status = fmt.Sprintf("Marked %d episodes finished.", len(items))
			f.Selected = nil
		case "A":
			playable := slices.DeleteFunc(items, func(item source.MediaItem) bool { _, err := m.mediaPlaybackAddress(item); return err != nil })
			if m.replaceMediaQueue(append(slices.Clone(m.MediaQueue), playable...)) {
				v.Status = fmt.Sprintf("Queued %d selected episodes.", len(playable))
				f.Selected = nil
			} else {
				v.Status = m.PlaybackStatus
			}
		case "S":
			next, cmd := m.startInboxDownloads(items)
			return next, cmd, true
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m model) startInboxDownloads(items []source.MediaItem) (tea.Model, tea.Cmd) {
	v := &m.Podcasts
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	m.EpisodeDownloadRequest++
	request := m.EpisodeDownloadRequest
	progress := &downloadProgress{}
	v.DownloadCancel, v.DownloadProgress = cancel, progress
	v.Status = fmt.Sprintf("Downloading %d selected episodes…", len(items))
	return m, func() tea.Msg {
		success := 0
		var lastErr error
		for _, item := range items {
			if ctx.Err() != nil {
				break
			}
			progress.Written.Store(0)
			progress.Expected.Store(0)
			if err := savePodcastDownloadWithProgress(ctx, item, progress); err != nil {
				lastErr = err
			} else {
				success++
			}
		}
		status := fmt.Sprintf("%d of %d episodes available offline.", success, len(items))
		if lastErr != nil {
			status += " " + safeDiagnostic(lastErr.Error())
		}
		return episodeDownloadMsg{Request: request, Status: status}
	}
}
