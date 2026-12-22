package musicbrainz

import "time"

type Recording struct {
	ID string

	Artist string
	Title  string

	Score    int
	Duration time.Duration

	ISRCs []string

	Disambiguation string
	Releases       []Release

	artistCredits []artistCreditResponse
	relationships []recordingRelationship
}

type Release struct {
	ID      string
	Title   string
	Date    string
	Country string

	ReleaseGroup ReleaseGroup
}

type ReleaseGroup struct {
	ID string

	Title            string
	FirstReleaseDate string

	PrimaryType    string
	SecondaryTypes []string
}
