package observation

import (
	"bufio"
	"encoding/gob"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const checkpointMinSize = 4 << 20
const checkpointVersion = 1

type journalVersion struct {
	Size, Modified int64
	Device, Inode  uint64
}

func journalVersionOf(info os.FileInfo) journalVersion {
	key := journalVersion{Size: info.Size(), Modified: info.ModTime().UnixNano()}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		key.Device = uint64(stat.Dev)
		key.Inode = uint64(stat.Ino)
	}
	return key
}

type journalCheckpoint struct {
	Version          int
	Journal          journalVersion
	PreviousStations []StationObservation
	PreviousMedia    []MediaObservation
	Tracks           []RadioTrackListen
	SavedTracks      map[[2]string]SavedTrack
	IntentChoices    []IntentChoice
	Endpoints        map[string]map[string]EndpointOutcome
}

func (s *ListeningSink) restoreCheckpoint(journal *os.File) bool {
	info, err := journal.Stat()
	if err != nil || info.Size() < checkpointMinSize {
		return false
	}
	file, err := os.Open(s.path + ".checkpoint")
	if err != nil {
		return false
	}
	defer file.Close()
	var snapshot journalCheckpoint
	if gob.NewDecoder(bufio.NewReader(io.LimitReader(file, info.Size()*2))).Decode(&snapshot) != nil ||
		snapshot.Version != checkpointVersion || snapshot.Journal != journalVersionOf(info) {
		return false
	}
	if current, err := journal.Stat(); err != nil || journalVersionOf(current) != snapshot.Journal {
		return false
	}
	s.previous.stations, s.previous.media = snapshot.PreviousStations, snapshot.PreviousMedia
	s.tracks, s.savedTracks, s.intentChoices, s.endpoints = snapshot.Tracks, snapshot.SavedTracks, snapshot.IntentChoices, snapshot.Endpoints
	return true
}

// Checkpoint stores a rebuildable snapshot when the journal is large enough
// to benefit. The journal is read under the writer lock so all writers are included.
func (s *ListeningSink) Checkpoint() error {
	if s.path == "" {
		return nil
	}
	info, err := os.Stat(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() < checkpointMinSize {
		return nil
	}
	unlock, err := lockJournal(s.path)
	if err != nil {
		return err
	}
	defer unlock()
	journal, err := os.Open(s.path)
	if err != nil {
		return err
	}
	defer journal.Close()
	info, err = journal.Stat()
	if err != nil {
		return err
	}
	fresh := &ListeningSink{MemorySink: NewMemorySink(), path: s.path}
	if fresh.restoreCheckpoint(journal) {
		return nil
	}
	fresh.readJournal(journal)
	if fresh.err != nil {
		return fresh.err
	}
	return fresh.writeCheckpoint(journalVersionOf(info))
}

func (s *ListeningSink) writeCheckpoint(key journalVersion) error {
	snapshot := journalCheckpoint{Version: checkpointVersion, Journal: key,
		PreviousStations: s.previous.stations, PreviousMedia: s.previous.media,
		Tracks: s.tracks, SavedTracks: s.savedTracks, IntentChoices: s.intentChoices, Endpoints: s.endpoints}
	file, err := os.CreateTemp(filepath.Dir(s.path), ".history-checkpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writer := bufio.NewWriterSize(file, 128<<10)
	err = gob.NewEncoder(writer).Encode(snapshot)
	if err == nil {
		err = writer.Flush()
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), s.path+".checkpoint")
}
