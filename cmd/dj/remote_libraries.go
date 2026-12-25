package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type remoteLibraryConfig struct {
	ID            string
	Provider      source.Kind
	URL, Username string
}

type remoteLibraries struct {
	Navidrome []*navidrome.Client
	Jellyfin  []*jellyfin.Client
}

var remoteLibraryID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)

func openExtraRemoteLibraries() (remoteLibraries, func(), error) {
	path, err := appConfigPath("remote-libraries.json")
	if err != nil {
		return remoteLibraries{}, func() {}, err
	}
	items, err := readOptionalJSON[[]remoteLibraryConfig](path)
	if err != nil {
		return remoteLibraries{}, func() {}, err
	}
	if len(items) > 8 {
		return remoteLibraries{}, func() {}, errors.New("configure at most eight additional remote libraries")
	}
	var result remoteLibraries
	var closers []func()
	var failures []error
	seen := make(map[string]bool)
	for _, item := range items {
		envID := strings.ToUpper(item.ID)
		if !remoteLibraryID.MatchString(item.ID) || seen[envID] {
			failures = append(failures, errors.New("additional library IDs must be unique names containing letters, digits, or underscores"))
			continue
		}
		seen[envID] = true
		prefix := "DJ_MORSECODE_LIBRARY_" + envID
		switch item.Provider {
		case source.KindNavidrome:
			client, close, err := navidrome.OpenNamed(item.ID, item.URL, os.Getenv(prefix+"_API_KEY"))
			if err != nil || client == nil {
				failures = append(failures, fmt.Errorf("could not configure Navidrome library %q", item.ID))
				continue
			}
			result.Navidrome = append(result.Navidrome, client)
			closers = append(closers, close)
		case source.KindJellyfin:
			client, close, err := jellyfin.OpenNamed(item.ID, item.URL, item.Username, os.Getenv(prefix+"_PASSWORD"))
			if err != nil || client == nil {
				failures = append(failures, fmt.Errorf("could not configure Jellyfin library %q", item.ID))
				continue
			}
			result.Jellyfin = append(result.Jellyfin, client)
			closers = append(closers, close)
		default:
			failures = append(failures, fmt.Errorf("unsupported provider for library %q", item.ID))
		}
	}
	return result, func() {
		for _, close := range closers {
			if close != nil {
				close()
			}
		}
	}, errors.Join(failures...)
}

func (m model) navidromeFor(item source.MediaItem) *navidrome.Client {
	for _, client := range m.ExtraRemoteLibraries.Navidrome {
		if client.Owns(item) {
			return client
		}
	}
	return m.Navidrome
}
func (m model) jellyfinFor(item source.MediaItem) *jellyfin.Client {
	for _, client := range m.ExtraRemoteLibraries.Jellyfin {
		if client.Owns(item) {
			return client
		}
	}
	return m.Jellyfin
}

type librarySearchClient interface {
	remoteMusicLibrary
	Search(context.Context, string) ([]source.MediaItem, error)
}
type combinedRemoteMusic struct {
	Clients    []librarySearchClient
	BrowseItem func(source.MediaItem) remoteMusicLibrary
}

func (c combinedRemoteMusic) Browse(ctx context.Context, query string) ([]source.MediaItem, error) {
	return c.search(ctx, query, false)
}
func (c combinedRemoteMusic) Search(ctx context.Context, query string) ([]source.MediaItem, error) {
	return c.search(ctx, query, true)
}
func (c combinedRemoteMusic) search(ctx context.Context, query string, tracks bool) ([]source.MediaItem, error) {
	type result struct {
		Items []source.MediaItem
		Err   error
	}
	channels := make([]chan result, len(c.Clients))
	for i, client := range c.Clients {
		ch := make(chan result, 1)
		channels[i] = ch
		go func() {
			if tracks {
				items, err := client.Search(ctx, query)
				ch <- result{items, err}
			} else {
				items, err := client.Browse(ctx, query)
				ch <- result{items, err}
			}
		}()
	}
	var items []source.MediaItem
	var failures []error
	for _, ch := range channels {
		select {
		case result := <-ch:
			items = append(items, result.Items...)
			failures = append(failures, result.Err)
		case <-ctx.Done():
			return items, ctx.Err()
		}
	}
	return items, errors.Join(failures...)
}
func (c combinedRemoteMusic) Children(ctx context.Context, item source.MediaItem) ([]source.MediaItem, error) {
	client := c.BrowseItem(item)
	if client == nil {
		return nil, errors.New("the selected library is unavailable")
	}
	return client.Children(ctx, item)
}

func (m model) remoteSearch(kind source.Kind) combinedRemoteMusic {
	var result combinedRemoteMusic
	switch kind {
	case source.KindNavidrome:
		if m.Navidrome != nil {
			result.Clients = append(result.Clients, m.Navidrome)
		}
		for _, client := range m.ExtraRemoteLibraries.Navidrome {
			result.Clients = append(result.Clients, client)
		}
		result.BrowseItem = func(item source.MediaItem) remoteMusicLibrary {
			if client := m.navidromeFor(item); client != nil {
				return client
			}
			return nil
		}
	case source.KindJellyfin:
		if m.Jellyfin != nil {
			result.Clients = append(result.Clients, m.Jellyfin)
		}
		for _, client := range m.ExtraRemoteLibraries.Jellyfin {
			result.Clients = append(result.Clients, client)
		}
		result.BrowseItem = func(item source.MediaItem) remoteMusicLibrary {
			if client := m.jellyfinFor(item); client != nil {
				return client
			}
			return nil
		}
	}
	return result
}

func (m model) hasRemoteLibrary(kind source.Kind) bool {
	return len(m.remoteSearch(kind).Clients) > 0
}
