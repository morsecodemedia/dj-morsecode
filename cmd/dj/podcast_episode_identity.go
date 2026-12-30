package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const podcastEpisodeAliasesFile = "podcast-episode-aliases.json"

func applyEpisodeAliases(feed podcast.Feed) podcast.Feed {
	path, err := appConfigPath(podcastEpisodeAliasesFile)
	if err != nil {
		return feed
	}
	aliases, _ := readOptionalJSON[map[string]map[string]string](path)
	mapping := aliases[feed.URL]
	if len(mapping) == 0 {
		return feed
	}
	feed.Episodes = slices.Clone(feed.Episodes)
	seen := make(map[string]bool, len(feed.Episodes))
	for _, item := range feed.Episodes {
		seen[item.Ref.ID] = true
	}
	for i, item := range feed.Episodes {
		if canonical := mapping[item.Ref.ID]; canonical != "" && !seen[canonical] {
			feed.Episodes[i].Ref.ID = canonical
			seen[canonical] = true
		}
	}
	return feed
}

func reviewPodcastEpisodeIDs(feedURL string, in io.Reader, out io.Writer) error {
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return err
	}
	old, ok := feeds[feedURL]
	if !ok {
		return fmt.Errorf("refresh the subscribed feed cache first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	fresh, err := podcast.RefreshPublicFeed(ctx, feedURL, podcast.Feed{})
	if err != nil {
		return err
	}
	path, err := appConfigPath(podcastEpisodeAliasesFile)
	if err != nil {
		return err
	}
	current, err := readOptionalJSON[map[string]map[string]string](path)
	if err != nil {
		return err
	}
	missing := func(item source.MediaItem, others []source.MediaItem) bool {
		return !slices.ContainsFunc(others, func(other source.MediaItem) bool { return other.Ref.ID == item.Ref.ID })
	}
	type match struct{ old, next source.MediaItem }
	var candidates []match
	for _, previous := range old.Episodes {
		if !missing(previous, fresh.Episodes) {
			continue
		}
		var hits []source.MediaItem
		for _, next := range fresh.Episodes {
			if !missing(next, old.Episodes) || current[feedURL][next.Ref.ID] == previous.Ref.ID {
				continue
			}
			if previous.Ref.URI == next.Ref.URI || (strings.EqualFold(previous.Title, next.Title) && !previous.PublishedAt.IsZero() && previous.PublishedAt.Equal(next.PublishedAt)) {
				hits = append(hits, next)
			}
		}
		if len(hits) == 1 {
			candidates = append(candidates, match{previous, hits[0]})
		}
	}
	var unique []match
	for _, candidate := range candidates {
		count := 0
		for _, other := range candidates {
			if other.next.Ref.ID == candidate.next.Ref.ID {
				count++
			}
		}
		if count == 1 {
			unique = append(unique, candidate)
		}
	}
	for i, candidate := range unique {
		fmt.Fprintf(out, "%d · %q → %q · enclosure match %t · publication match %t\n", i+1, candidate.old.Title, candidate.next.Title, candidate.old.Ref.URI == candidate.next.Ref.URI, candidate.old.PublishedAt.Equal(candidate.next.PublishedAt))
	}
	if len(unique) == 0 {
		_, err = fmt.Fprintln(out, "No unambiguous episode identity changes.")
		return err
	}
	scanner := bufio.NewScanner(in)
	fmt.Fprintln(out, "Enter the match numbers to approve, separated by spaces.")
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) == "" {
		return scanner.Err()
	}
	selected, err := reviewedQueueNumbers(scanner.Text(), len(unique))
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[map[string]map[string]string](path)
		if err != nil {
			return err
		}
		if !maps.Equal(latest[feedURL], current[feedURL]) {
			return errStateChanged
		}
		if latest == nil {
			latest = make(map[string]map[string]string)
		}
		if latest[feedURL] == nil {
			latest[feedURL] = make(map[string]string)
		}
		for _, n := range selected {
			match := unique[n-1]
			latest[feedURL][match.next.Ref.ID] = match.old.Ref.ID
		}
		return saveStateJSON(path, latest)
	})
}

func inspectEpisodeAliases(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 && len(args) != 3 || len(args) == 3 && args[1] != "--undo" {
		return fmt.Errorf("use dj podcast-episode-aliases FEED_URL [--undo NEW_GUID]")
	}
	path, err := appConfigPath(podcastEpisodeAliasesFile)
	if err != nil {
		return err
	}
	aliases, err := readOptionalJSON[map[string]map[string]string](path)
	if err != nil {
		return err
	}
	feed := args[0]
	for _, id := range slices.Sorted(maps.Keys(aliases[feed])) {
		fmt.Fprintf(out, "%q → %q\n", id, aliases[feed][id])
	}
	if len(args) == 1 {
		return nil
	}
	id := args[2]
	old, ok := aliases[feed][id]
	if !ok {
		return fmt.Errorf("choose an approved mapping")
	}
	item := source.MediaItem{Kind: source.MediaEpisode, Ref: source.ItemRef{ID: old, Source: source.Source{Kind: source.KindPodcast, URI: feed}}}
	bookmarkPath, err := mediaBookmarksDir(item)
	if err != nil {
		return err
	}
	bookmarks, err := readMediaBookmarks(bookmarkPath)
	if err != nil {
		return err
	}
	_, states, err := openEpisodeStatus()
	if err != nil {
		return err
	}
	_, status := states[progressKey(item)]
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	_, heard, _ := sink.ListeningObservations()
	listens := 0
	for _, event := range heard {
		if progressKey(event.Item) == progressKey(item) {
			listens++
		}
	}
	fmt.Fprintf(out, "Undo %q · %d existing moments · %d existing listens · status recorded %t. Existing records keep their original identity %q.\n", id, len(bookmarks), listens, status, old)
	yes, err := confirmTransfer(in, out)
	if err != nil || !yes {
		return err
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[map[string]map[string]string](path)
		if err != nil {
			return err
		}
		if !maps.Equal(aliases[feed], current[feed]) {
			return errStateChanged
		}
		delete(current[feed], id)
		if err := saveStateJSON(path, current); err != nil {
			return err
		}
		cache, _, err := openEpisodeCache()
		if err != nil {
			return err
		}
		return withStateLock(cache, func() error {
			_, feeds, err := openEpisodeCache()
			if err != nil {
				return err
			}
			cached, ok := feeds[feed]
			if !ok {
				return nil
			}
			cached.ETag, cached.Modified = "", ""
			feeds[feed] = cached
			return saveStateJSON(cache, feeds)
		})
	})
}
