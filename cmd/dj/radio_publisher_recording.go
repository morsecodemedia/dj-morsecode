package main

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/musicbrainz"
)

func reviewedPublisherRecording(item metadata.PlaybackItem, play publisherRadioPlay, candidate metadata.EnrichmentCandidate) (metadata.EnrichmentMatch, metadata.MatchStatus) {
	if play.LivePerformance || play.RecordingID == "" || !item.SameTrackIdentity(metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: candidate.Artist, Title: candidate.Title}) {
		return metadata.EnrichmentMatch{}, metadata.MatchNone
	}
	var id string
	for _, identifier := range candidate.Identifiers {
		if identifier.Scheme == metadata.IdentifierMusicBrainz {
			id = identifier.Value
			break
		}
	}
	variant := strings.ToLower(candidate.Variant)
	if id != play.RecordingID || strings.Contains(variant, "live") || strings.Contains(variant, "demo") || strings.Contains(variant, "remix") {
		return metadata.EnrichmentMatch{}, metadata.MatchNone
	}
	candidate.ProviderScore = 1
	return metadata.MatchEnrichment(item, []metadata.EnrichmentCandidate{candidate})
}

func lookupPublisherRecording(play publisherRadioPlay, item metadata.PlaybackItem, track string, generation uint64) tea.Cmd {
	if play.LivePerformance || !recordingIDPattern.MatchString(play.RecordingID) {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		client := musicbrainz.NewClient("dj-morsecode (https://github.com/morsecodemedia/dj-morsecode)")
		recording, err := client.LookupRecording(ctx, play.RecordingID)
		msg := enrichmentMsg{TrackID: track, Generation: generation, Err: err, PublisherVerified: true}
		if err == nil {
			msg.Match, msg.Status = reviewedPublisherRecording(item, play, musicbrainz.Candidate(recording))
		}
		return msg
	}
}
