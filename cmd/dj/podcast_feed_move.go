package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
)

func refreshSubscribedPodcast(ctx context.Context, sub podcastSubscription, cached podcast.Feed) (podcast.Feed, error) {
	if sub.PublisherURL == "" {
		if cached.FetchedFrom != "" && cached.FetchedFrom != sub.URL {
			cached = podcast.Feed{}
		}
		feed, err := podcast.RefreshFeed(ctx, sub.URL, cached)
		return applyEpisodeAliases(feed), err
	}
	// Keep cache validators scoped to the current publisher endpoint.
	if cached.FetchedFrom == sub.PublisherURL {
		cached.URL = sub.PublisherURL
	} else {
		cached = podcast.Feed{}
	}
	feed, err := podcast.RefreshPublicFeed(ctx, sub.PublisherURL, cached)
	if err != nil {
		return podcast.Feed{}, err
	}
	return applyEpisodeAliases(preservePodcastFeedIdentity(feed, sub.URL)), nil
}

func preservePodcastFeedIdentity(feed podcast.Feed, identity string) podcast.Feed {
	feed.FetchedFrom = feed.URL
	feed.URL = identity
	for i := range feed.Episodes {
		feed.Episodes[i].Ref.Source.URI = identity
	}
	return feed
}

func movePodcastFeed(oldURL, newURL string, in io.Reader, out io.Writer) error {
	oldAddress, err := podcast.WebURL(oldURL, nil)
	if err != nil {
		return err
	}
	newAddress, err := podcast.WebURL(newURL, nil)
	if err != nil {
		return err
	}
	path, subs, err := openPodcastSubscriptions()
	if err != nil {
		return err
	}
	index := slices.IndexFunc(subs, func(sub podcastSubscription) bool { return sub.URL == oldAddress.String() })
	if index < 0 {
		return fmt.Errorf("the original feed must be a current subscription")
	}
	for i, sub := range subs {
		if i != index && (sub.URL == newAddress.String() || sub.PublisherURL == newAddress.String()) {
			return fmt.Errorf("the replacement feed already belongs to a different subscription")
		}
	}
	before := slices.Clone(subs)
	next := newAddress.String()
	if next == subs[index].URL {
		next = ""
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		feed, err := podcast.RefreshPublicFeed(ctx, next, podcast.Feed{})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Replacement feed %q contains %d episodes. Stable episode IDs keep their progress and downloads.\n", feed.Title, len(feed.Episodes))
	}
	if next == subs[index].PublisherURL {
		return nil
	}
	approved, err := confirmTransfer(in, out)
	if err != nil || !approved {
		return err
	}
	subs[index].PublisherURL = next
	return saveReviewedPreference(path, func() ([]podcastSubscription, error) { return readOptionalJSON[[]podcastSubscription](path) }, before, subs)
}
