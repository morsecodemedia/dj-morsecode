package main

import "github.com/morsecodemedia/dj-morsecode/internal/metadata"

// Each key identifies the studio recording discussed by the linked episode.
var djStories = map[string]metadata.TrackNote{
	"f0b167f5-1456-4d8f-8216-532e30617c37": { // beabadoobee — Coming Home
		Text:   "Beabadoobee started writing this song while homesick during a break on Taylor Swift’s tour.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/beabadoobee",
	},
	"e6def49c-c92d-4f94-a842-ab38f0b14e52": { // The Postal Service — The District Sleeps Alone Tonight
		Text:   "Jimmy Tamborello turned Jenny Lewis’s backing vocals into a loop by accident.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-postal-service",
	},
	"66908b7f-050f-4e8d-82b0-a768a3d80c63": { // Fleetwood Mac — Go Your Own Way
		Text:   "Lindsey Buckingham suggested a Rolling Stones drum pattern, and Mick Fleetwood made it his own.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/fleetwood-mac",
	},
}

func curatedDJStory(track metadata.CanonicalTrack) (metadata.TrackNote, bool) {
	for _, id := range track.Identifiers {
		if id.Scheme == metadata.IdentifierMusicBrainz {
			if note, ok := djStories[id.Value]; ok {
				return note, true
			}
		}
	}
	return metadata.TrackNote{}, false
}
