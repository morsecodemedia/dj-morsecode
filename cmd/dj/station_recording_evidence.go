package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/lastfm"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/musicbrainz"
)

const djMusicBrainzUserAgent = "DJ MorseCode/1.0.0 (https://github.com/morsecodemedia/dj-morsecode)"

type stationRecordingMatch interface {
	Enrich(context.Context, metadata.PlaybackItem) (metadata.EnrichmentMatch, metadata.MatchStatus, error)
}

type stationRecordingTags interface {
	Contextualize(context.Context, metadata.CanonicalTrack) (metadata.TrackContext, bool, error)
}

func inspectStationRecordings(samples []stationTrackSample, out io.Writer) []stationEvidence {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	var tags stationRecordingTags
	if key := strings.TrimSpace(os.Getenv("LASTFM_API_KEY")); key != "" {
		tags = lastfm.NewContextProvider(lastfm.NewClient(key))
	}
	return stationRecordingEvidence(ctx, samples, musicbrainz.NewEnricher(musicbrainz.NewClient(djMusicBrainzUserAgent)), tags, out)
}

func stationRecordingEvidence(ctx context.Context, samples []stationTrackSample, matcher stationRecordingMatch, tagger stationRecordingTags, out io.Writer) []stationEvidence {
	var evidence []stationEvidence
	for _, sample := range samples[:min(len(samples), 3)] {
		if ctx.Err() != nil {
			break
		}
		track := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: sample.Artist, Title: sample.Title}
		match, status, err := matcher.Enrich(ctx, track)
		id := musicBrainzRecordingID(match.Track)
		if err != nil || status != metadata.MatchAccepted || id == "" {
			fmt.Fprintf(out, "No confirmed recording for %q by %q.\n", sample.Title, sample.Artist)
			continue
		}
		link := "https://musicbrainz.org/recording/" + id
		fmt.Fprintf(out, "Confirmed recording %q by %q · %s\n", match.Track.Title, match.Track.Artist, link)
		if tagger == nil {
			continue
		}
		result, ok, err := tagger.Contextualize(ctx, match.Track)
		if err != nil || !ok {
			continue
		}
		var values []string
		for _, tag := range result.Tags {
			if tag.TrackCount > 0 && cleanStationName(tag.Name) != "" {
				values = append(values, cleanStationName(tag.Name))
			}
			if len(values) == 8 {
				break
			}
		}
		if len(values) > 0 {
			value := strings.Join(values, ", ")
			fmt.Fprintf(out, "Last.fm track tags for %q · %s (%s)\n", match.Track.Title, value, link)
			evidence = append(evidence, stationEvidence{source: "Last.fm tags for confirmed recording " + link, text: value})
		}
	}
	return evidence
}

func musicBrainzRecordingID(track metadata.CanonicalTrack) string {
	for _, id := range track.Identifiers {
		if id.Scheme == metadata.IdentifierMusicBrainz && recordingIDPattern.MatchString(id.Value) {
			return strings.ToLower(id.Value)
		}
	}
	return ""
}
