package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
)

type playbackSnapshot struct {
	Duration time.Duration
	Position time.Duration

	RawTitle string
	Artist   string
	Title    string
	Album    string
	TrackID  string
	Path     string

	EntryID int64
	RootID  int64
	IsRadio bool
	IsIdle  bool
	Paused  bool
	Muted   bool
	Volume  float64
	Audible bool
	Valid   bool
	Error   string

	Metadata map[string]string
	MediaEnd mpv.PlaybackEnd
}

func snapshotPlayback(playback *player.Player) playbackSnapshot {
	entry, root, err := playback.PlayingEntry()
	if err != nil {
		return playbackSnapshot{Error: err.Error()}
	}
	idle, err := playback.CoreIdle()
	if err != nil {
		return playbackSnapshot{Error: err.Error()}
	}
	paused, err := playback.PauseState()
	if err != nil {
		return playbackSnapshot{Error: err.Error()}
	}
	snapshot := playbackSnapshot{
		EntryID: entry, RootID: root, IsIdle: idle, Paused: paused, Valid: true,
		Muted: playback.Muted(), Volume: playback.Volume(),
	}
	if entry == 0 {
		snapshot.MediaEnd = playback.PlaybackEnd()
		return snapshot
	}

	snapshot.Path = playback.Path()
	snapshot.Duration = playback.Duration()
	snapshot.Position = playback.Position()
	snapshot.RawTitle = playback.Title()
	snapshot.Artist = playback.Artist()
	snapshot.Title = playback.TrackTitle()
	snapshot.Album = playback.Album()
	snapshot.TrackID = fmt.Sprintf("%d\x00%s", entry, snapshot.RawTitle)
	snapshot.Metadata = playback.Metadata()
	snapshot.Audible = !idle && !paused && playback.Audible()

	active, _, err := playback.PlayingEntry()
	if err != nil || active != entry {
		return playbackSnapshot{Error: "playback changed while sampling"}
	}
	snapshot.MediaEnd = playback.PlaybackEnd()
	return snapshot
}
