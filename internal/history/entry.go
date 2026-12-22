package history

import (
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Kind string

const (
	KindStation Kind = "station"
	KindMedia   Kind = "media"
	KindTrack   Kind = "track"
)

type Entry struct {
	SessionID string
	Kind      Kind

	StationID string
	Media     source.MediaItem
	Artist    string
	Title     string

	PlayedAt time.Time
}
