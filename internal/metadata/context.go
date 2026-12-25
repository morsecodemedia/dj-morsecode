package metadata

import "slices"

type ContextTag struct {
	Name string

	TrackCount  int
	ArtistCount int

	Providers []string
}

type TrackContext struct {
	Release     ReleaseContext
	Artist      ArtistContext
	Genres      []string
	Tags        []ContextTag
	Notes       []TrackNote
	Credits     []RecordingCredit
	Connections []RecordingConnection
}

type RecordingConnection struct {
	Name, Artist, Relation, URL, Provider string
}

type RecordingCredit struct {
	Name, Role, URL string
}

type ArtistContext struct {
	Name           string
	Type           string
	Disambiguation string
	Begin          string
	BeginArea      string
	Area           string
	URL            string
}

type TrackNote struct {
	Text   string
	Source string
	URL    string
}

type ReleaseContext struct {
	Title    string
	Date     string
	Provider string
}

type ReleaseEvidence struct {
	ReleaseTitle string
	ReleaseDate  string

	GroupID               string
	GroupTitle            string
	GroupFirstReleaseDate string

	PrimaryType    string
	SecondaryTypes []string

	Provider string
}

type TagScope string

const (
	TagScopeTrack  TagScope = "track"
	TagScopeArtist TagScope = "artist"
)

type TagEvidence struct {
	Name  string
	Count int
	Scope TagScope

	Provider string
}

func MergeTrackContext(
	current TrackContext,
	incoming TrackContext,
) TrackContext {

	if incoming.Release.Title != "" ||
		incoming.Release.Date != "" {

		current.Release =
			incoming.Release

	}

	if len(incoming.Tags) > 0 {

		current.Tags = mergeContextTags(
			current.Tags,
			incoming.Tags,
		)

	}

	if len(incoming.Genres) > 0 {

		current.Genres = append(
			[]string(nil),
			incoming.Genres...,
		)

	}

	if incoming.Artist.Name != "" {
		current.Artist = incoming.Artist
	}
	if len(incoming.Credits) > 0 {
		current.Credits = slices.Clone(incoming.Credits)
	}
	if len(incoming.Connections) > 0 {
		current.Connections = slices.Clone(incoming.Connections)
	}
	if len(incoming.Notes) > 0 {
		notes := slices.Clone(current.Notes)
		for _, note := range incoming.Notes {
			if !slices.Contains(notes, note) {
				notes = append(notes, note)
			}
		}
		current.Notes = notes
	}

	return current

}
