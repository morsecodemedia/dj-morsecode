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
	path, err := podcastDownloadPath(item)
	if err != nil {
		return err
	}
	if _, size := localPodcastEpisode(item); size > 0 {
		return saveStateJSON(path+".json", item)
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
	if res.ContentLength > episodeDownloadLimit {
		return errors.New("episode exceeds the download size limit")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".episode-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	n, err := io.Copy(temp, io.LimitReader(res.Body, episodeDownloadLimit+1))
	if n == 0 || n > episodeDownloadLimit {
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
	if err := os.Link(temp.Name(), path); err != nil {
		return err
	}
	return saveStateJSON(path+".json", item)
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
	return m, func() tea.Msg { return episodeDownloadMsg{Request: request, Err: savePodcastDownload(ctx, item)} }
}

func (m model) removeEpisodeDownload() model {
	v := &m.Podcasts
	item := v.RemoveDownload
	path, err := podcastDownloadPath(item)
	if err == nil {
		err = os.Remove(path)
	}
	if err == nil || os.IsNotExist(err) {
		_ = os.Remove(path + ".json")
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
	if msg.Err != nil {
		v.Status = msg.Err.Error()
	} else {
		v.Status = "Episode available offline."
		if v.Offline {
			v.OfflineItems, _ = downloadedEpisodes()
		}
	}
	return m
}
