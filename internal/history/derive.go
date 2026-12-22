package history

import (
	"sort"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func Derive(
	stations []observation.StationObservation,
	media []observation.MediaObservation,
	tracks []observation.RadioTrackListen,
) []Entry {

	entries := make(
		[]Entry,
		0,
		len(stations)+len(media)+len(tracks),
	)

	for _, observed := range stations {

		if observed.Kind !=
			observation.StationTuneConfirmed {

			continue
		}

		entries = append(
			entries,
			Entry{
				Kind:      KindStation,
				SessionID: observed.SessionID,
				StationID: observed.StationID,
				PlayedAt:  observed.ObservedAt,
			},
		)

	}

	for _, observed := range media {

		if !observed.Item.Valid() {
			continue
		}

		entries = append(
			entries,
			Entry{
				Kind:      KindMedia,
				SessionID: observed.SessionID,
				Media:     observed.Item,
				PlayedAt:  observed.ObservedAt,
			},
		)

	}

	for _, track := range tracks {
		if track.StationID == "" || track.Artist == "" || track.Title == "" || track.PlayedAt.IsZero() {
			continue
		}
		entries = append(entries, Entry{
			Kind:      KindTrack,
			SessionID: track.SessionID,
			StationID: track.StationID,
			Artist:    track.Artist,
			Title:     track.Title,
			PlayedAt:  track.PlayedAt,
		})
	}

	sort.SliceStable(
		entries,
		func(i int, j int) bool {

			return entries[i].PlayedAt.Before(
				entries[j].PlayedAt,
			)

		},
	)

	return entries
}
