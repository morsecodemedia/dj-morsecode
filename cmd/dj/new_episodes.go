package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type episodeCacheMsg struct {
	Request  uint64
	Feeds    map[string]podcast.Feed
	Failures int
}

func openEpisodeCache() (string, map[string]podcast.Feed, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "dj-morsecode", "podcast-feeds.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return path, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var feeds map[string]podcast.Feed
	if err = json.Unmarshal(data, &feeds); err != nil {
		return "", nil, fmt.Errorf("read podcast cache: %w", err)
	}
	return path, feeds, nil
}

func (m model) recentEpisodes() []source.MediaItem {
	return m.inboxEpisodes(time.Now())
}

func (m model) refreshNewEpisodes() (tea.Model, tea.Cmd) {
	view := &m.Podcasts
	if view.Cancel != nil {
		view.Cancel()
	}
	view.New = true
	view.Feed = podcast.Feed{}
	view.Index = 0
	view.Status = "Refreshing followed feeds…"
	view.Request++
	request := view.Request
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	view.Cancel = cancel
	subs := slices.Clone(m.PodcastSubscriptions)
	cached := maps.Clone(m.EpisodeCache)
	return m, func() tea.Msg {
		type feedResult struct {
			feed podcast.Feed
			err  error
		}
		work := make(chan podcastSubscription)
		results := make(chan feedResult, len(subs))
		var workers sync.WaitGroup
		for range min(4, len(subs)) {
			workers.Go(func() {
				for sub := range work {
					feed, err := refreshSubscribedPodcast(ctx, sub, cached[sub.URL])
					results <- feedResult{feed, err}
				}
			})
		}
		for _, sub := range subs {
			work <- sub
		}
		close(work)
		workers.Wait()
		close(results)
		msg := episodeCacheMsg{Request: request, Feeds: make(map[string]podcast.Feed)}
		for result := range results {
			if result.err != nil {
				msg.Failures++
				continue
			}
			msg.Feeds[result.feed.URL] = result.feed
		}
		return msg
	}
}

func (m model) updateEpisodeCache(msg episodeCacheMsg) model {
	view := &m.Podcasts
	if !view.Open || !view.New || view.Request != msg.Request {
		return m
	}
	if view.Cancel != nil {
		view.Cancel()
		view.Cancel = nil
	}
	if m.EpisodeCache == nil {
		m.EpisodeCache = make(map[string]podcast.Feed)
	}
	for url, feed := range msg.Feeds {
		m.EpisodeCache[url] = feed
	}
	view.Status = ""
	if msg.Failures > 0 {
		view.Status = fmt.Sprintf("%d feeds unavailable. Showing cached episodes where available.", msg.Failures)
	}
	if m.EpisodeCachePath != "" {
		if err := saveStateJSON(m.EpisodeCachePath, m.EpisodeCache); err != nil {
			view.Status = appendPlaybackStatus(view.Status, "Save podcast cache: "+err.Error())
		}
	}
	return m
}

func (m model) autoPodcastDownloads(feeds map[string]podcast.Feed) []source.MediaItem {
	if !slices.ContainsFunc(m.PodcastSubscriptions, func(sub podcastSubscription) bool { return sub.AutoDownload > 0 && len(feeds[sub.URL].Episodes) > 0 }) {
		return nil
	}
	var items []source.MediaItem
	scheduled := make(map[string]bool)
	entries, _ := readOfflineJobs()
	for _, entry := range entries {
		if !entry.Job.RunAfter.IsZero() {
			scheduled[progressKey(entry.Job.Item)] = true
		}
	}
	for _, sub := range m.PodcastSubscriptions {
		if sub.AutoDownload <= 0 {
			continue
		}
		episodeList := slices.Clone(feeds[sub.URL].Episodes)
		slices.SortStableFunc(episodeList, func(a, b source.MediaItem) int { return b.PublishedAt.Compare(a.PublishedAt) })
		picked := 0
		for _, item := range episodeList {
			if item.PublishedAt.IsZero() || m.episodeState(item) == episodeFinished {
				continue
			}
			picked++
			if _, size := localPodcastEpisode(item); size == 0 && !scheduled[progressKey(item)] {
				items = append(items, item)
			}
			if picked == min(5, sub.AutoDownload) {
				break
			}
		}
	}
	return items
}
