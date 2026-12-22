package main

import "github.com/morsecodemedia/dj-morsecode/internal/metadata"

// Each key identifies the studio recording discussed by the linked episode.
var djStories = map[string]metadata.TrackNote{
	"7563cdc1-4fc1-4c94-a846-5029b81e9f37": { // Semisonic — Closing Time
		Text:   "The producer used a rehearsal recording as his template, right down to the piano part.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/semisonic",
	},
	"37c3ca42-5737-4f68-8679-6940983733bb": { // The Killers — Rut
		Text:   "Brandon Flowers wrote this on the upright piano he bought for his kids.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/the-killers",
	},
	"259f2ce9-e3a6-47f1-9c55-199d74d63661": { // R.E.M. — Try Not to Breathe
		Text:   "Michael Stipe drew on memories of his grandmother Laura when he wrote the lyrics.",
		Source: "Song Exploder",
		URL:    "https://songexploder.net/rem",
	},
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
