package observation

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type SavedTrack struct {
	Artist     string
	Title      string
	SavedAt    time.Time
	Media      source.MediaItem   `json:",omitzero"`
	Alternates []source.MediaItem `json:",omitempty"`
}

type savedTrackChange struct {
	Track   SavedTrack
	Removed bool
	Import  string `json:",omitempty"`
}

type IntentChoice struct {
	Kind      string
	ID        string
	ChosenAt  time.Time
	LocalHour int
}

func savedTrackKey(artist, title string) [2]string {
	return [2]string{strings.ToLower(strings.Join(strings.Fields(artist), " ")),
		strings.ToLower(strings.Join(strings.Fields(title), " "))}
}

func (s *ListeningSink) applySavedTrack(change savedTrackChange) {
	if s.savedTracks == nil {
		s.savedTracks = make(map[[2]string]SavedTrack)
	}
	key := savedTrackKey(change.Track.Artist, change.Track.Title)
	if change.Removed {
		delete(s.savedTracks, key)
	} else {
		s.savedTracks[key] = change.Track
	}
}

func (s *ListeningSink) SaveTrack(track SavedTrack) error {
	if existing, ok := s.savedTracks[savedTrackKey(track.Artist, track.Title)]; ok {
		if !track.Media.Valid() || existing.Media == track.Media && slices.Equal(existing.Alternates, track.Alternates) {
			return nil
		}
		track.SavedAt = existing.SavedAt
	}
	return s.changeSavedTrack(savedTrackChange{Track: track})
}

func (s *ListeningSink) RemoveSavedTrack(track SavedTrack) error {
	return s.changeSavedTrack(savedTrackChange{Track: track, Removed: true})
}

func (s *ListeningSink) changeSavedTrack(change savedTrackChange) error {
	if err := s.save(listeningRecord{SavedTrack: &change}); err != nil {
		return err
	}
	s.applySavedTrack(change)
	return nil
}

func (s *ListeningSink) SavedTrack(artist, title string) (SavedTrack, bool) {
	track, ok := s.savedTracks[savedTrackKey(artist, title)]
	track.Alternates = slices.Clone(track.Alternates)
	return track, ok
}

func (s *ListeningSink) IsTrackSaved(artist, title string) bool {
	_, ok := s.savedTracks[savedTrackKey(artist, title)]
	return ok
}

func (s *ListeningSink) HasSavedTracks() bool {
	return len(s.savedTracks) > 0
}

func (s *ListeningSink) SavedTracks() []SavedTrack {
	list := make([]SavedTrack, 0, len(s.savedTracks))
	for _, track := range s.savedTracks {
		list = append(list, track)
	}
	slices.SortFunc(list, func(a, b SavedTrack) int {
		if order := b.SavedAt.Compare(a.SavedAt); order != 0 {
			return order
		}
		if order := cmp.Compare(a.Artist, b.Artist); order != 0 {
			return order
		}
		return cmp.Compare(a.Title, b.Title)
	})
	return list
}

func (s *ListeningSink) RecordIntentChoice(choice IntentChoice) error {
	if err := s.save(listeningRecord{IntentChoice: &choice}); err != nil {
		return err
	}
	s.intentChoices = append(s.intentChoices, choice)
	return nil
}

func (s *ListeningSink) IntentChoices() []IntentChoice {
	return slices.Clone(s.intentChoices)
}
