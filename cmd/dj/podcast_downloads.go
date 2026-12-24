package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const episodeDownloadLimit = 1 << 30

type episodeDownloadMsg struct {
	Request uint64
	Status  string
	Err     error
}

func podcastDownloadDir() (string, error) {
	root, err := os.UserConfigDir()
	return filepath.Join(root, "dj-morsecode", "podcast-downloads"), err
}

func podcastDownloadPath(item source.MediaItem) (string, error) {
	if item.Ref.Source.Kind != source.KindPodcast || !item.Valid() {
		return "", errors.New("select a podcast episode")
	}
	dir, err := podcastDownloadDir()
	return filepath.Join(dir, fmt.Sprintf("%x.audio", sha256.Sum256([]byte(progressKey(item))))), err
}

func localPodcastEpisode(item source.MediaItem) (string, int64) {
	path, err := podcastDownloadPath(item)
	if err != nil {
		return "", 0
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return "", 0
	}
	return path, info.Size()
}

func savePodcastDownload(ctx context.Context, item source.MediaItem) error {
	return savePodcastDownloadWithProgress(ctx, item, nil)
}

func savePodcastDownloadWithProgress(ctx context.Context, item source.MediaItem, progress *downloadProgress) error {
	path, err := podcastDownloadPath(item)
	if err != nil {
		return err
	}
	if _, size := localPodcastEpisode(item); size > 0 {
		available := false
		err := withFileLock(filepath.Join(filepath.Dir(path), ".budget-lock"), func() error {
			_, size := localPodcastEpisode(item)
			available = size > 0
			if available {
				return saveStateJSON(path+".json", item)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if available {
			saveOfflineEpisodeMetadata(ctx, item)
			return nil
		}
	}
	address, err := remote.URL(item.Ref.URI, nil)
	if err != nil {
		return err
	}
	client := remote.Client(0, item.Ref.Source.URI)
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("could not download from publisher")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("publisher returned HTTP %d", res.StatusCode)
	}
	mime := strings.ToLower(strings.TrimSpace(strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0]))
	if mime != "" && mime != "application/octet-stream" && !strings.HasPrefix(mime, "audio/") {
		return errors.New("publisher returned a non-audio response")
	}
	dir := filepath.Dir(path)
	usage, err := offlineDiskUsage(dir)
	if err != nil {
		return err
	}
	remaining := min(int64(episodeDownloadLimit), podcastBudget()-usage)
	if remaining <= 0 {
		return errors.New("offline storage budget reached")
	}
	if res.ContentLength > remaining {
		return errors.New("episode exceeds the download size limit")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".episode-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	var writer io.Writer = temp
	if progress != nil {
		progress.Expected.Store(res.ContentLength)
		writer = io.MultiWriter(temp, progress)
	}
	n, err := io.Copy(writer, io.LimitReader(res.Body, remaining+1))
	if n == 0 || n > remaining {
		err = errors.New("episode is empty or exceeds the download size limit")
	}
	if err == nil {
		err = temp.Sync()
	}
	if err = errors.Join(err, temp.Close()); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := installEpisodeDownload(temp.Name(), path, n, item); err != nil {
		return err
	}
	saveOfflineEpisodeMetadata(ctx, item)
	return nil
}

func downloadedEpisodes() ([]source.MediaItem, error) {
	dir, err := podcastDownloadDir()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var items []source.MediaItem
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".audio.json") {
			continue
		}
		info, err := file.Info()
		if err != nil || info.Size() > 64<<10 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		var item source.MediaItem
		if err == nil && json.Unmarshal(data, &item) == nil {
			if path, size := localPodcastEpisode(item); size > 0 && filepath.Base(path)+".json" == file.Name() {
				items = append(items, item)
			}
		}
	}
	slices.SortFunc(items, func(a, b source.MediaItem) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})
	return items, nil
}

func (m model) startEpisodeDownload(item source.MediaItem) (tea.Model, tea.Cmd) {
	v := &m.Podcasts
	if v.DownloadCancel != nil {
		return m, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	m.EpisodeDownloadRequest++
	request := m.EpisodeDownloadRequest
	v.DownloadCancel, v.Status = cancel, "Downloading "+item.Title+"…"
	progress := &downloadProgress{}
	v.DownloadProgress = progress
	return m, func() tea.Msg {
		return episodeDownloadMsg{Request: request, Err: savePodcastDownloadWithProgress(ctx, item, progress)}
	}
}

func (m model) removeEpisodeDownload() model {
	v := &m.Podcasts
	item := v.RemoveDownload
	path, err := podcastDownloadPath(item)
	if err == nil {
		err = deleteOfflineEpisode(path, false)
	}
	if err == nil || os.IsNotExist(err) {
		v.Status = "Download removed."
		if v.Offline {
			v.OfflineItems, _ = downloadedEpisodes()
		}
	} else {
		v.Status = err.Error()
	}
	v.RemoveDownload = source.MediaItem{}
	return m
}

func (m model) receiveEpisodeDownload(msg episodeDownloadMsg) model {
	v := &m.Podcasts
	if v.DownloadCancel == nil || msg.Request != m.EpisodeDownloadRequest {
		return m
	}
	v.DownloadCancel()
	v.DownloadCancel = nil
	v.DownloadProgress = nil
	if msg.Status != "" {
		v.Status = msg.Status
		v.Inbox.Selected = nil
	} else if msg.Err != nil {
		v.Status = msg.Err.Error()
	} else {
		v.Status = "Episode available offline."
		if v.Offline {
			v.OfflineItems, _ = downloadedEpisodes()
		}
	}
	return m
}
