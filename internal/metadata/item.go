package metadata

import "time"

type PlaybackItemType string

const (
	PlaybackUnknown       PlaybackItemType = ""
	PlaybackTrack         PlaybackItemType = "track"
	PlaybackAdvertisement PlaybackItemType = "advertisement"
	PlaybackStationID     PlaybackItemType = "station-id"
	PlaybackProgram       PlaybackItemType = "program"
)

type PlaybackItem struct {
	Type PlaybackItemType

	Artist string
	Title  string
	Album  string

	RawTitle string
	Duration time.Duration

	SourceFields map[string]string
}

func (i PlaybackItem) IsTrack() bool {
	return i.Type == PlaybackTrack
}

func (i PlaybackItem) Observed() bool {

	return i.RawTitle != ""

}

func (i PlaybackItem) DisplayTitle() string {

	if !i.IsTrack() {
		return ""
	}

	if i.Artist == "" {
		return i.Title
	}

	if i.Title == "" {
		return i.Artist
	}

	return i.Artist + " - " + i.Title

}

// HasTrackIdentity requires both parts of the identity reported by the stream.
func (i PlaybackItem) HasTrackIdentity() bool {
	return i.IsTrack() && normalizeIdentity(i.Artist) != "" && normalizeIdentity(i.Title) != ""
}

// SameTrackIdentity ignores presentation changes in recognized track metadata.
func (i PlaybackItem) SameTrackIdentity(other PlaybackItem) bool {
	return i.HasTrackIdentity() && other.HasTrackIdentity() &&
		sameIdentity(i.Artist, other.Artist) && sameIdentity(i.Title, other.Title)
}
