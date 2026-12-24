package observation

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const checkpointMinSize = 4 << 20
const checkpointVersion = 4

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
	ListeningTime    map[timeSource]ListeningTime
	Version          int
	Journal          journalVersion
	PrefixDigest     [32]byte
	PreviousStations []StationObservation
	PreviousMedia    []MediaObservation
	Tracks           []RadioTrackListen
	SavedTracks      map[[2]string]SavedTrack
	IntentChoices    []IntentChoice
	Endpoints        map[string]map[string]EndpointOutcome
	EndpointRecent   map[string]map[string][]EndpointOutcome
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
	if gob.NewDecoder(bufio.NewReader(io.LimitReader(file, info.Size()*2))).Decode(&snapshot) != nil {
		return false
	}
	observed := journalVersionOf(info)
	if snapshot.Version != checkpointVersion {
		return false
	}
	exact := snapshot.Journal == observed
	if !exact {
		prior := snapshot.Journal
		if snapshot.Version != checkpointVersion || prior.Size <= 0 || observed.Size <= prior.Size || observed.Device != prior.Device || observed.Inode != prior.Inode {
			return false
		}
		boundary := make([]byte, 2)
		if _, err := journal.ReadAt(boundary, prior.Size-1); err != nil || !bytes.Contains(boundary, []byte{'\n'}) {
			return false
		}
		digest, err := journalPrefixDigest(journal, prior.Size)
		if err != nil || digest != snapshot.PrefixDigest {
			return false
		}
	}
	if current, err := journal.Stat(); err != nil || journalVersionOf(current) != observed {
		return false
	}

	s.previous.stations, s.previous.media = snapshot.PreviousStations, snapshot.PreviousMedia
	s.tracks, s.savedTracks, s.intentChoices, s.endpoints = snapshot.Tracks, snapshot.SavedTracks, snapshot.IntentChoices, snapshot.Endpoints
	s.endpointRecent = snapshot.EndpointRecent
	s.timePersisted = snapshot.ListeningTime
	if !exact {
		s.readJournal(io.NewSectionReader(journal, snapshot.Journal.Size, observed.Size-snapshot.Journal.Size))
	}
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
	if !fresh.restoreCheckpoint(journal) {
		fresh.readJournal(journal)
	}
	if fresh.err != nil {
		return fresh.err
	}
	key := journalVersionOf(info)
	digest, err := journalPrefixDigest(journal, key.Size)
	if err != nil {
		return err
	}
	return fresh.writeCheckpoint(key, digest)
}

func journalPrefixDigest(journal *os.File, size int64) ([32]byte, error) {
	var digest [32]byte
	hash := sha256.New()
	n, err := io.Copy(hash, io.NewSectionReader(journal, 0, size))
	if err == nil && n != size {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		copy(digest[:], hash.Sum(nil))
	}
	return digest, err
}

func (s *ListeningSink) writeCheckpoint(key journalVersion, digest [32]byte) error {
	snapshot := journalCheckpoint{Version: checkpointVersion, Journal: key, PrefixDigest: digest,
		PreviousStations: s.previous.stations, PreviousMedia: s.previous.media,
		Tracks: s.tracks, SavedTracks: s.savedTracks, IntentChoices: s.intentChoices, Endpoints: s.endpoints, EndpointRecent: s.endpointRecent, ListeningTime: s.timePersisted}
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
