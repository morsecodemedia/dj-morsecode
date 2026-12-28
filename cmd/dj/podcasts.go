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
	URL          string
	PublisherURL string `json:",omitempty"`
	Title        string
	AutoDownload int `json:",omitempty"`
}

type podcastView struct {
	Open             bool
	Editing          bool
	New              bool
	Inbox            inboxFilter
	Input            string
	Index            int
	Feed             podcast.Feed
	Status           string
	Request          uint64
	Cancel           context.CancelFunc
	Offline          bool
	OfflineItems     []source.MediaItem
	DownloadCancel   context.CancelFunc
	DownloadProgress *downloadProgress
	Cleanup          []source.MediaItem
	CleanupIndex     int
	RemoveDownload   source.MediaItem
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
		read := func() ([]podcastSubscription, error) {
			return readOptionalJSON[[]podcastSubscription](m.PodcastPath)
		}
		if err := saveReviewedPreference(m.PodcastPath, read, m.PodcastSubscriptions, items); err != nil {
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
		if items, _ := downloadedEpisodes(); len(items) > 0 {
			return m, nil
		}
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
	sub := podcastSubscription{URL: address}
	if i := slices.IndexFunc(m.PodcastSubscriptions, func(candidate podcastSubscription) bool { return candidate.URL == address }); i >= 0 {
		sub = m.PodcastSubscriptions[i]
	}
	return m, func() tea.Msg {
		feed, err := refreshSubscribedPodcast(ctx, sub, podcast.Feed{})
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
		if index >= 0 {
			subscription.AutoDownload = subscriptions[index].AutoDownload
			subscription.PublisherURL = subscriptions[index].PublisherURL
		}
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
	if len(view.Cleanup) > 0 {
		return m.updateOfflineCleanup(key.String()), nil
	}
	if view.RemoveDownload.Valid() {
		switch key.String() {
		case "y":
			return m.removeEpisodeDownload(), nil
		case "esc", "n":
			view.Status = ""
			view.RemoveDownload = source.MediaItem{}
		}
		return m, nil
	}
	switch key.String() {
	case "esc":
		if view.DownloadCancel != nil {
			view.DownloadCancel()
			view.DownloadCancel = nil
			view.DownloadProgress = nil
			view.Status = "Download canceled."
			return m, nil
		}
		if view.Offline {
			view.Offline = false
			view.Index = 0
			view.Status = ""
			return m, nil
		}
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
	episodeView := view.New || view.Offline || view.Feed.URL != ""
	count := len(m.PodcastSubscriptions)
	if episodeView {
		count = len(episodes)
	}
	index := min(view.Index, max(0, count-1))
	if next, cmd, handled := m.inboxAction(key.String(), episodes, index); handled {
		return next, cmd
	}
	switch key.String() {
	case "up", "k":
		view.Index = max(0, index-1)
	case "down", "j":
		view.Index = min(index+1, max(0, count-1))
	case "o":
		if !episodeView {
			items, err := downloadedEpisodes()
			if err != nil {
				view.Status = err.Error()
				return m, nil
			}
			view.Offline, view.OfflineItems, view.Index, view.Status = true, items, 0, ""
		}
	case "x":
		if view.Offline && view.DownloadCancel == nil {
			return m.reviewOfflineCleanup(), nil
		}
	case "P":
		if view.Offline && count > 0 {
			return m.toggleEpisodeProtection(episodes[index]), nil
		}
	case "s":
		if episodeView && count > 0 && view.DownloadCancel == nil {
			item := episodes[index]
			if _, size := localPodcastEpisode(item); size == 0 {
				return m.startEpisodeDownload(item)
			}
			view.RemoveDownload = item
			view.Status = "Remove this offline copy? y confirm • esc cancel"
		}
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
	case "D":
		if !episodeView && count > 0 {
			subscriptions := slices.Clone(m.PodcastSubscriptions)
			sub := &subscriptions[index]
			sizes := []int{0, 1, 3, 5}
			sub.AutoDownload = sizes[(max(0, slices.Index(sizes, sub.AutoDownload))+1)%len(sizes)]
			if m.storeSubscriptions(subscriptions) {
				if sub.AutoDownload == 0 {
					view.Status = "Automatic downloads are off for this show."
				} else {
					view.Status = fmt.Sprintf("Download up to %d recent unfinished episodes per refresh.", sub.AutoDownload)
				}
			}
		}
	case "d":
		if !episodeView && count > 0 && m.storeSubscriptions(slices.Delete(slices.Clone(m.PodcastSubscriptions), index, index+1)) {
			view.Index = min(index, max(0, count-2))
		}
	case "r":
		if view.New {
			return m.refreshNewEpisodes()
		}
		if !view.Offline && view.Feed.URL != "" {
			return m.readPodcastFeed(view.Feed.URL, false)
		}
	case "m", "enter", "a", "p":
		if count == 0 || view.DownloadCancel != nil {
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
	if len(view.Cleanup) > 0 {
		return m.renderOfflineCleanup()
	}
	title, footer := "PODCASTS", "enter episodes • n new • o offline • f follow RSS • D auto download • d unfollow • esc back"
	var labels []string
	if view.Editing {
		labels = []string{"Feed URL  " + view.Input + "▏"}
		footer = "enter follow • ctrl+u clear • esc back"
	} else if view.New || view.Offline || view.Feed.URL != "" {
		title = view.Feed.Title
		if view.New {
			title = "PODCAST INBOX"
		}
		if view.Offline {
			var bytes int64
			for _, item := range view.OfflineItems {
				_, size := localPodcastEpisode(item)
				bytes += size
			}
			title = fmt.Sprintf("OFFLINE EPISODES · %.1f / %.0f MiB", float64(bytes)/(1<<20), float64(podcastBudget())/(1<<20))
		}
		footer = "enter play • p resume • a queue • m status • s download/remove • r refresh • esc back"
		if view.New {
			footer = "tab show • v status • t age • space select • M mark finished • A queue • S download • " + footer
		}
		if view.Offline {
			footer = "P protect • x cleanup • " + footer
		}
		for _, episode := range m.podcastEpisodes() {
			label := episode.Ref.Name + " • " + string(m.episodeState(episode))
			if _, size := localPodcastEpisode(episode); size > 0 {
				label += fmt.Sprintf(" • offline %.1f MiB", float64(size)/(1<<20))
			}
			if view.Offline && episodeProtected(episode) {
				label += " • kept"
			}
			if view.New {
				label = episode.PublishedAt.Local().Format("Jan 2") + "  " + episode.Artist + " • " + label
				if view.Inbox.Selected[progressKey(episode)] {
					label = "✓ " + label
				}
			}
			if position := m.mediaPosition(episode); position > 0 {
				label += " • " + position.String()
			}
			labels = append(labels, label)
		}
	} else {
		for _, feed := range m.PodcastSubscriptions {
			label := feed.Title
			if feed.AutoDownload > 0 {
				label += fmt.Sprintf(" · auto download %d", feed.AutoDownload)
			}
			labels = append(labels, label)
		}
	}
	var rows []string
	if view.New {
		age := "Any age"
		if days := inboxAges[view.Inbox.Age]; days > 0 {
			age = fmt.Sprintf("Last %d days", days)
		}
		rows = append(rows, m.inboxShow()+" · "+inboxStatuses[view.Inbox.Status]+" · "+age)
	}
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
	} else if view.Offline {
		rows = append(rows, "No downloaded episodes.")
	} else if view.New {
		rows = append(rows, "No episodes match these filters.")
	} else if view.Feed.URL != "" {
		rows = append(rows, "No playable audio episodes.")
	} else {
		rows = append(rows, "Press f to follow a podcast by RSS URL.")
	}
	if view.Status != "" {
		status := view.Status
		if p := view.DownloadProgress; p != nil {
			status += fmt.Sprintf("  %.1f MiB", float64(p.Written.Load())/(1<<20))
			if total := p.Expected.Load(); total > 0 {
				status += fmt.Sprintf(" / %.1f MiB", float64(total)/(1<<20))
			}
		}
		rows = append(rows, status)
	}
	return ui.RenderInfoList(title, rows, m.Width, footer)
}

func (m model) podcastEpisodes() []source.MediaItem {
	if m.Podcasts.Offline {
		return m.Podcasts.OfflineItems
	}
	if m.Podcasts.New {
		return m.recentEpisodes()
	}
	return m.Podcasts.Feed.Episodes
}
