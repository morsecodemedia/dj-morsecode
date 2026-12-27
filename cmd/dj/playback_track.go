package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type playbackTrack struct {
	Track metadata.NowPlaying

	Album    string
	Duration time.Duration
	TrackID  string

	Observed bool
}

func (m model) resolvePlaybackTrack(
	snapshot playbackSnapshot,
) (model, playbackTrack) {

	result := playbackTrack{
		Track: metadata.Resolve(
			snapshot.RawTitle,
		),
		Album:    snapshot.Album,
		Duration: snapshot.Duration,
		TrackID:  snapshot.TrackID,
	}

	if snapshot.IsRadio {
		prior := m.PlaybackItem
		observedItem := metadata.Normalize(
			snapshot.Metadata,
		)
		if station, ok := m.CurrentStation(); ok && station.SpokenWord() {
			observedItem = spokenStationItem(snapshot, observedItem)
		}

		if observedItem.Observed() {

			result.Observed = true
			m.PlaybackItem = observedItem

		}

		if m.PlaybackItem.IsTrack() {
			// Some live playlist variants expose a window duration in mpv.
			// Only the broadcaster's metadata can describe the track length.
			result.Duration = m.PlaybackItem.Duration
			result.Track.RawTitle =
				m.PlaybackItem.RawTitle

			result.Track.Artist =
				m.PlaybackItem.Artist

			result.Track.Title =
				m.PlaybackItem.Title

			result.Track.Valid = true

			result.Album =
				m.PlaybackItem.Album

			result.TrackID =
				strconv.FormatInt(snapshot.EntryID, 10) +
					"\x00" +
					m.PlaybackItem.Artist +
					"\x00" +
					m.PlaybackItem.Title
			if m.PlaybackItem.Album != "" {
				result.TrackID += "\x00" + m.PlaybackItem.Album
			}
			if m.LastTrack != "" && m.RadioLyricsClock.root == snapshot.RootID && m.RadioLyricsClock.entry == snapshot.EntryID &&
				prior.SameTrackIdentity(m.PlaybackItem) && (prior.Album == "" || m.PlaybackItem.Album == "" || strings.EqualFold(prior.Album, m.PlaybackItem.Album)) {
				result.TrackID = m.LastTrack
			}

		} else {

			result.Track.Valid = false

		}

		return m, result
	}

	m.PlaybackItem =
		metadata.PlaybackItem{}
	if result.Album == "" {
		result.Album = m.SourceMedia.Album
	}

	if m.SourceMedia.Ref.Source.Kind == source.KindLocal {
		result.Track.Artist, result.Track.Title = localTrackInfo(m.SourceMedia, snapshot)
		result.Track.RawTitle = result.Track.Title
		result.Track.Valid = result.Track.Title != ""
		result.TrackID = strconv.FormatInt(snapshot.EntryID, 10) + "\x00local\x00" + m.SourceMedia.Ref.ID
		return m, result
	}

	if m.SourceMedia.Valid() {

		if m.SourceMedia.Artist != "" {

			result.Track.Artist =
				m.SourceMedia.Artist

		}

		if m.SourceMedia.Title != "" {

			result.Track.Title =
				m.SourceMedia.Title

			result.Track.RawTitle =
				m.SourceMedia.Title

			result.Track.Valid = true

		}

		if m.SourceMedia.Ref.ID != "" {

			result.TrackID =
				strconv.FormatInt(snapshot.EntryID, 10) + "\x00" + string(m.SourceMedia.Ref.Source.Kind) +
					"\x00" +
					m.SourceMedia.Ref.ID

		}

	}

	if result.Track.Artist == "" &&
		snapshot.Artist != "" {

		result.Track.Artist =
			snapshot.Artist

	}

	if result.Track.Title == "" &&
		snapshot.Title != "" {

		result.Track.Title =
			snapshot.Title

	}

	return m, result

}

func spokenStationItem(snapshot playbackSnapshot, item metadata.PlaybackItem) metadata.PlaybackItem {
	if item.IsTrack() && metadata.DetectSource(snapshot.Metadata) != metadata.SourceGeneric {
		return item
	}
	program := strings.TrimSpace(snapshot.Metadata["program"])
	if program == "" {
		program = strings.TrimSpace(snapshot.Metadata["show"])
	}
	if program == "" && snapshot.Album != "" && snapshot.Artist != "" && snapshot.Title != "" {
		item.Type, item.Artist, item.Title = metadata.PlaybackTrack, snapshot.Artist, snapshot.Title
		item.RawTitle, item.Album = snapshot.Title, snapshot.Album
		return item
	}
	if program == "" {
		program = item.RawTitle
	}
	if program != "" && item.Type != metadata.PlaybackAdvertisement && item.Type != metadata.PlaybackStationID {
		item.Type, item.Title, item.RawTitle = metadata.PlaybackProgram, program, program
		item.Artist = strings.TrimSpace(snapshot.Metadata["presenter"])
		if item.Artist == "" {
			item.Artist = strings.TrimSpace(snapshot.Metadata["host"])
		}
		item.Album, item.Duration = "", 0
	}
	return item
}

func localTrackInfo(item source.MediaItem, snapshot playbackSnapshot) (string, string) {
	artist := strings.TrimSpace(snapshot.Artist)
	if artist == "" {
		artist = item.Artist
	}
	title := strings.TrimSpace(snapshot.Title)
	if title == "" {
		title = item.Title
	}
	if title == "" {
		name := filepath.Base(filepath.FromSlash(item.Ref.Name))
		title = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return artist, title
}
