package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type podcastSubscription struct {
	URL   string
	Title string
}

type podcastView struct {
	Open    bool
	Editing bool
	New     bool
	Input   string
	Index   int
	Feed    podcast.Feed
	Status  string
	Request uint64
	Cancel  context.CancelFunc
}

type podcastFeedMsg struct {
	Request uint64
	Feed    podcast.Feed
	Follow  bool
	Err     error
}

func openPodcastSubscriptions() (string, []podcastSubscription, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "dj-morsecode", "podcasts.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return path, nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	var subscriptions []podcastSubscription
	if err := json.Unmarshal(data, &subscriptions); err != nil {
		return "", nil, fmt.Errorf("read podcasts: %w", err)
	}
	return path, subscriptions, nil
}

func (m *model) storeSubscriptions(items []podcastSubscription) bool {
	if m.PodcastPath != "" {
		if err := saveStateJSON(m.PodcastPath, items); err != nil {
			m.Podcasts.Status = "Save podcasts: " + err.Error()
			return false
		}
	}
	m.PodcastSubscriptions = items
	return true
}

func (m model) openPodcasts() (tea.Model, tea.Cmd) {
	m = m.leaveCommandMode()
	m.Podcasts = podcastView{Open: true, Request: m.Podcasts.Request + 1}
	if len(m.PodcastSubscriptions) == 0 {
		m.Podcasts.Editing = true
	}
	return m, nil
}

func (m model) readPodcastFeed(address string, follow bool) (tea.Model, tea.Cmd) {
	view := &m.Podcasts
	if _, err := podcast.WebURL(address, nil); err != nil {
		view.Status = err.Error()
		return m, nil
	}
	if view.Cancel != nil {
		view.Cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	view.Cancel = cancel
	view.Request++
	request := view.Request
	view.Status = "Loading podcast feed…"
	return m, func() tea.Msg {
		feed, err := podcast.ReadFeed(ctx, address)
		return podcastFeedMsg{Request: request, Feed: feed, Follow: follow, Err: err}
	}
}

func (m model) updatePodcastFeed(msg podcastFeedMsg) model {
	view := &m.Podcasts
	if !view.Open || view.Request != msg.Request || view.Cancel == nil {
		return m
	}
	view.Cancel()
	view.Cancel = nil
	if msg.Err != nil {
		view.Status = msg.Err.Error()
		return m
	}
	if msg.Follow {
		subscriptions := slices.Clone(m.PodcastSubscriptions)
		index := slices.IndexFunc(subscriptions, func(item podcastSubscription) bool { return item.URL == msg.Feed.URL })
		subscription := podcastSubscription{URL: msg.Feed.URL, Title: msg.Feed.Title}
		if index < 0 {
			subscriptions = append(subscriptions, subscription)
		} else {
			subscriptions[index] = subscription
		}
		if !m.storeSubscriptions(subscriptions) {
			return m
		}
	}
	view.Feed, view.Index, view.Editing, view.Status = msg.Feed, 0, false, ""
	return m
}

func (m model) updatePodcasts(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	view := &m.Podcasts
	switch key.String() {
	case "esc":
		if view.Cancel != nil {
			view.Cancel()
			view.Cancel = nil
			view.Status = ""
		}
		if view.Editing {
			view.Editing = false
			return m, nil
		}
		if view.New {
			view.New = false
			view.Request++
			view.Index = 0
			return m, nil
		}
		if view.Feed.URL != "" {
			view.Feed = podcast.Feed{}
			view.Index = 0
			return m, nil
		}
		view.Open = false
		return m, nil
	}
	if view.Editing {
		if key.String() == "enter" {
			return m.readPodcastFeed(view.Input, true)
		}
		if view.Cancel == nil {
			view.Input = editLine(view.Input, key)
		}
		return m, nil
	}
	if view.Cancel != nil && !view.New {
		return m, nil
	}
	episodes := m.podcastEpisodes()
	episodeView := view.New || view.Feed.URL != ""
	count := len(m.PodcastSubscriptions)
	if episodeView {
		count = len(episodes)
	}
	index := min(view.Index, max(0, count-1))
	switch key.String() {
	case "up", "k":
		view.Index = max(0, index-1)
	case "down", "j":
		view.Index = min(index+1, max(0, count-1))
	case "n":
		if !episodeView {
			return m.refreshNewEpisodes()
		}
	case "+", "f":
		if !episodeView {
			view.Editing = true
			view.Input = ""
			view.Status = ""
		}
	case "d":
		if !episodeView && count > 0 && m.storeSubscriptions(slices.Delete(slices.Clone(m.PodcastSubscriptions), index, index+1)) {
			view.Index = min(index, max(0, count-2))
		}
	case "r":
		if view.New {
			return m.refreshNewEpisodes()
		}
		if view.Feed.URL != "" {
			return m.readPodcastFeed(view.Feed.URL, false)
		}
	case "m", "enter", "a", "p":
		if count == 0 {
			return m, nil
		}
		if !episodeView && key.String() == "enter" {
			return m.readPodcastFeed(m.PodcastSubscriptions[index].URL, false)
		}
		if !episodeView {
			return m, nil
		}
		item := episodes[index]
		switch key.String() {
		case "m":
			var status episodeStatus
			switch m.episodeState(item) {
			case episodeUnplayed:
				status = episodeStarted
			case episodeStarted:
				status = episodeFinished
			case episodeFinished:
				status = episodeUnplayed
			}
			if m.setEpisodeStatus(item, status) {
				if status == episodeUnplayed {
					m = m.storeMediaPosition(item, 0)
				}
				m.Podcasts.Status = string(status) + ": " + item.Ref.Name
			} else {
				m.Podcasts.Status = m.PlaybackStatus
			}
		case "a":
			m = m.enqueueMedia(item)
			m.Podcasts.Status = m.PlaybackStatus
		case "p", "enter":
			var next model
			var started bool
			if key.String() == "p" {
				next, started = m.resumeMedia(item)
			} else {
				next, started = m.loadSourceMedia(item)
			}
			if started {
				next.Podcasts.Open = false
				if next.Podcasts.Cancel != nil {
					next.Podcasts.Cancel()
					next.Podcasts.Cancel = nil
				}
			} else {
				next.Podcasts.Status = next.PlaybackStatus
			}
			m = next
		}
	}
	return m, nil
}

func (m model) renderPodcasts() string {
	view := m.Podcasts
	title, footer := "PODCASTS", "enter episodes • n new • f follow RSS • d unfollow • esc back"
	var labels []string
	if view.Editing {
		labels = []string{"Feed URL  " + view.Input + "▏"}
		footer = "enter follow • ctrl+u clear • esc back"
	} else if view.New || view.Feed.URL != "" {
		title = view.Feed.Title
		if view.New {
			title = "NEW EPISODES"
		}
		footer = "enter play • p resume • a queue • m status • r refresh • esc back"
		for _, episode := range m.podcastEpisodes() {
			label := episode.Ref.Name + " • " + string(m.episodeState(episode))
			if view.New {
				label = episode.PublishedAt.Local().Format("Jan 2") + "  " + episode.Artist + " • " + label
			}
			if position := m.mediaPosition(episode); position > 0 {
				label += " • " + position.String()
			}
			labels = append(labels, label)
		}
	} else {
		for _, feed := range m.PodcastSubscriptions {
			labels = append(labels, feed.Title)
		}
	}
	var rows []string
	if len(labels) > 0 {
		index := min(view.Index, len(labels)-1)
		if view.Editing {
			index = 0
		}
		count := max(1, m.infoListRows()-2)
		start := min(max(0, index-count/2), max(0, len(labels)-count))
		for i, label := range labels[start:min(len(labels), start+count)] {
			if i+start == index && !view.Editing {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	} else if view.New {
		rows = append(rows, "No dated unfinished episodes from followed feeds.")
	} else if view.Feed.URL != "" {
		rows = append(rows, "No playable audio episodes.")
	} else {
		rows = append(rows, "Press f to follow a podcast by RSS URL.")
	}
	if view.Status != "" {
		rows = append(rows, view.Status)
	}
	return ui.RenderInfoList(title, rows, m.Width, footer)
}

func (m model) podcastEpisodes() []source.MediaItem {
	if m.Podcasts.New {
		return m.recentEpisodes()
	}
	return m.Podcasts.Feed.Episodes
}
