package main

import (
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

func validPortableProfile(v listeningProfile) bool {
	return validQueueName(v.Name) && v.Variety.Bias >= 0 && v.Variety.Bias < len(varietyBiases) && v.Variety.Recent >= 0 && v.Variety.Recent <= 20 &&
		slices.Contains(spokenSpeeds, v.Speed) && !slices.ContainsFunc(v.Level[:], func(x int) bool { return x < 0 || x >= len(audioLevelStrengths) })
}

func exportPortablePreferences(state *portableState, includeRules bool) error {
	path, err := listeningProfilesPath()
	if err != nil {
		return err
	}
	profiles, err := readOptionalJSON[[]listeningProfile](path)
	if err != nil {
		return err
	}
	state.ListeningProfiles = slices.DeleteFunc(profiles, func(v listeningProfile) bool { return !validPortableProfile(v) })
	state.FollowedShows, err = readFollowedRadioShows()
	if err != nil || !includeRules {
		return err
	}
	_, subscriptions, err := openPodcastSubscriptions()
	if err != nil {
		return err
	}
	for _, sub := range subscriptions {
		if u, err := remote.URL(sub.URL, nil); err == nil && u.RawQuery == "" && sub.AutoDownload > 0 {
			state.PodcastRules = append(state.PodcastRules, sub)
		}
	}
	return nil
}

func reviewPortablePreferences(state portableState, out io.Writer) ([]recentCollectionReview, error) {
	var reviews []recentCollectionReview
	if len(state.ListeningProfiles) > 0 {
		path, err := listeningProfilesPath()
		if err != nil {
			return nil, err
		}
		current, err := readOptionalJSON[[]listeningProfile](path)
		if err != nil {
			return nil, err
		}
		profiles := slices.DeleteFunc(slices.Clone(state.ListeningProfiles), func(v listeningProfile) bool { return !validPortableProfile(v) })
		reviews = append(reviews, planCollectionMerge(path, current, profiles, func(v listeningProfile) string { return strings.ToLower(v.Name) }, "listening profile", out))
	}
	if len(state.FollowedShows) > 0 {
		path, err := followedRadioPath()
		if err != nil {
			return nil, err
		}
		current, err := readFollowedRadioShows()
		if err != nil {
			return nil, err
		}
		shows := slices.DeleteFunc(slices.Clone(state.FollowedShows), func(v followedRadioShow) bool {
			return !validPortableFollowedShow(v)
		})
		reviews = append(reviews, planCollectionMerge(path, current, shows, func(v followedRadioShow) string { return v.StationID + " / " + v.Title }, "followed show", out))
	}
	if len(state.PodcastRules) > 0 {
		path, current, err := openPodcastSubscriptions()
		if err != nil {
			return nil, err
		}
		next := slices.Clone(current)
		for _, rule := range state.PodcastRules {
			u, err := remote.URL(rule.URL, nil)
			if err != nil || u.RawQuery != "" || !slices.Contains([]int{1, 3, 5}, rule.AutoDownload) {
				continue
			}
			for i := range next {
				if next[i].URL == rule.URL && next[i].AutoDownload == 0 {
					next[i].AutoDownload = rule.AutoDownload
					fmt.Fprintf(out, "Set the download rule for %q.\n", cleanStationName(next[i].Title))
				}
			}
		}
		if !reflect.DeepEqual(current, next) {
			reviews = append(reviews, recentCollectionReview{write: func() error {
				return saveReviewedPreference(path, func() ([]podcastSubscription, error) {
					return readOptionalJSON[[]podcastSubscription](path)
				}, current, next)
			}})
		}
	}
	return reviews, nil
}

func validPortableFollowedShow(show followedRadioShow) bool {
	return cleanStationName(show.StationID) == show.StationID && show.StationID != "" &&
		validQueueName(show.Title) && len(show.ShowID) <= 300 && show.ReminderMinutes >= 0 && show.ReminderMinutes <= 60
}
