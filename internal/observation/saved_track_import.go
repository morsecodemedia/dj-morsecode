package observation

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var savedTrackImportID = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

// ImportSavedTracks adds missing tracks under the journal lock. The import ID
// identifies these entries for undo without claiming any previously saved rows.
func (s *ListeningSink) ImportSavedTracks(id string, tracks []SavedTrack) (int, error) {
	if s.path == "" || !savedTrackImportID.MatchString(id) {
		return 0, errors.New("invalid saved-track import destination or ID")
	}
	if len(tracks) == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return 0, err
	}
	unlock, err := lockJournal(s.path)
	if err != nil {
		return 0, err
	}
	defer unlock()

	current := openListeningSink(s.path)
	if err := current.Err(); err != nil {
		return 0, err
	}
	var data bytes.Buffer
	data.WriteByte('\n')
	encoder := json.NewEncoder(&data)
	var added []savedTrackChange
	for _, track := range tracks {
		key := savedTrackKey(track.Artist, track.Title)
		if key[1] == "" || current.IsTrackSaved(track.Artist, track.Title) {
			continue
		}
		change := savedTrackChange{Track: track, Import: id}
		if err := encoder.Encode(listeningRecord{SavedTrack: &change}); err != nil {
			return 0, err
		}
		added = append(added, change)
		current.applySavedTrack(change)
	}
	if len(added) == 0 {
		return 0, nil
	}
	file, err := os.OpenFile(s.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return 0, err
	}
	_, writeErr := file.Write(data.Bytes())
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return 0, err
	}
	for _, change := range added {
		s.applySavedTrack(change)
	}
	return len(added), nil
}

// PreviewSavedTrackImportUndo selects only the original rows written by this
// import, preserving subsequent saved-track changes and listening observations.
func (s *ListeningSink) PreviewSavedTrackImportUndo(id string) (HistoryDeletion, error) {
	if !savedTrackImportID.MatchString(id) {
		return HistoryDeletion{}, errors.New("invalid saved-track import ID")
	}
	return s.previewHistoryDeletion(func(record listeningRecord) bool {
		return record.SavedTrack != nil && record.SavedTrack.Import == id && !record.SavedTrack.Removed
	})
}
