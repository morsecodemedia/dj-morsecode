package source

import "time"

type MediaKind string

const (
	MediaUnknown   MediaKind = ""
	MediaStation   MediaKind = "station"
	MediaTrack     MediaKind = "track"
	MediaEpisode   MediaKind = "episode"
	MediaAudiobook MediaKind = "audiobook"
	MediaVideo     MediaKind = "video"
	MediaPlaylist  MediaKind = "playlist"
	MediaAlbum     MediaKind = "album"
	MediaArtist    MediaKind = "artist"
)

const MaxTranscriptAlternates = 4

type TranscriptLink struct {
	URL, Type string
}

type MediaItem struct {
	Kind       MediaKind
	QueueGroup string `json:",omitempty"`

	Ref ItemRef

	Artist               string
	Title                string
	Album                string                                  `json:",omitempty"`
	AlbumID              string                                  `json:",omitempty"`
	Genre                string                                  `json:",omitempty"`
	ISRC                 string                                  `json:",omitempty"`
	RecordingID          string                                  `json:",omitempty"`
	Duration             time.Duration                           `json:",omitempty"`
	AlbumArtist          string                                  `json:",omitempty"`
	DiscNumber           int                                     `json:",omitempty"`
	EnclosureBytes       int64                                   `json:",omitempty"`
	PublishedAt          time.Time                               `json:",omitzero"`
	ChaptersURL          string                                  `json:",omitempty"`
	TranscriptURL        string                                  `json:",omitempty"`
	TranscriptType       string                                  `json:",omitempty"`
	TranscriptAlternates [MaxTranscriptAlternates]TranscriptLink `json:",omitzero"`
	TrackNumber          int                                     `json:",omitempty"`
}

func (i MediaItem) Valid() bool {

	return i.Kind != MediaUnknown &&
		i.Ref.Valid()

}
