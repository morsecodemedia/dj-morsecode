package observation

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

type HistoryRange struct {
	From, Until             time.Time
	Stations, Media, Tracks bool
}

type HistoryDeletion struct {
	Count    int
	snapshot [32]byte
	match    func(listeningRecord) bool
}

func (r HistoryRange) match(record listeningRecord) bool {
	inside := func(t time.Time) bool { return !t.Before(r.From) && t.Before(r.Until) }
	return record.Time != nil && inside(record.Time.Day) && (r.Stations && record.Time.StationID != "" || r.Media && record.Time.MediaKind != "") ||
		r.Stations && record.Station != nil && record.Station.Kind == StationTuneConfirmed && inside(record.Station.ObservedAt) ||
		r.Media && record.Media != nil && inside(record.Media.ObservedAt) ||
		r.Tracks && record.Track != nil && inside(record.Track.PlayedAt)
}

func (s *ListeningSink) PreviewDeletion(window HistoryRange) (HistoryDeletion, error) {
	return s.previewHistoryDeletion(window.match)
}

func (s *ListeningSink) previewHistoryDeletion(match func(listeningRecord) bool) (HistoryDeletion, error) {
	if s.path == "" {
		return HistoryDeletion{}, errors.New("history is unavailable")
	}
	if err := s.FlushListeningTime(); err != nil {
		return HistoryDeletion{}, err
	}
	plan := HistoryDeletion{match: match}
	digest := sha256.New()
	n, err := filterHistory(s.path, match, digest, io.Discard)
	copy(plan.snapshot[:], digest.Sum(nil))
	plan.Count = n
	return plan, err
}

func (s *ListeningSink) ApplyDeletion(plan HistoryDeletion) error {
	if s.path == "" || plan.Count == 0 || plan.match == nil {
		return errors.New("no reviewed listening entries to delete")
	}
	if err := s.FlushListeningTime(); err != nil {
		return err
	}
	unlock, err := lockJournal(s.path)
	if err != nil {
		return err
	}
	defer unlock()
	file, err := os.CreateTemp(filepath.Dir(s.path), ".history-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writer := bufio.NewWriter(file)
	digest := sha256.New()
	count, err := filterHistory(s.path, plan.match, digest, writer)
	var observed [32]byte
	copy(observed[:], digest.Sum(nil))
	if err == nil && (observed != plan.snapshot || count != plan.Count) {
		err = errors.New("listening history changed; review again")
	}
	if err == nil {
		err = writer.Flush()
	}
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Remove(s.path + ".checkpoint"); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(file.Name(), s.path); err != nil {
		return err
	}
	next := openListeningSink(s.path)
	next.SessionID, next.Paused, next.HistoryRevision = s.SessionID, s.Paused, s.HistoryRevision+1
	*s = *next
	return nil
}

func filterHistory(path string, match func(listeningRecord) bool, digest hash.Hash, output io.Writer) (int, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer file.Close()
	reader := bufio.NewReader(io.TeeReader(file, digest))
	count := 0
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			record, valid := decodeListeningRecord(line)
			if valid && match(record) {
				count++
			} else if _, err := output.Write(line); err != nil {
				return 0, err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return count, nil
		}
		if readErr != nil {
			return 0, readErr
		}
	}
}

func lockJournal(path string) (func(), error) {
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = unix.Flock(int(lock.Fd()), unix.LOCK_EX)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		lock.Close()
		return nil, fmt.Errorf("lock listening journal: %w", err)
	}
	return func() { _ = lock.Close() }, nil
}

type HistoryRetention struct {
	Stations, Media, Tracks int
}

func (s *ListeningSink) PreviewRetention(r HistoryRetention, now time.Time) (HistoryDeletion, error) {
	if r.Stations < 0 || r.Media < 0 || r.Tracks < 0 {
		return HistoryDeletion{}, errors.New("retention days must be nonnegative")
	}
	stationCutoff, mediaCutoff, trackCutoff := now.AddDate(0, 0, -r.Stations), now.AddDate(0, 0, -r.Media), now.AddDate(0, 0, -r.Tracks)
	matches := func(event listeningRecord) bool {
		return event.Time != nil && (r.Stations > 0 && event.Time.StationID != "" && event.Time.Day.AddDate(0, 0, 1).Before(stationCutoff) ||
			r.Media > 0 && event.Time.MediaKind != "" && event.Time.Day.AddDate(0, 0, 1).Before(mediaCutoff)) ||
			r.Stations > 0 && event.Station != nil && event.Station.Kind == StationTuneConfirmed && event.Station.ObservedAt.Before(stationCutoff) ||
			r.Media > 0 && event.Media != nil && event.Media.ObservedAt.Before(mediaCutoff) ||
			r.Tracks > 0 && event.Track != nil && event.Track.PlayedAt.Before(trackCutoff)
	}
	return s.previewHistoryDeletion(matches)
}

type HistoryViewCounts struct{ Tunes, Stations, Tracks, Media, TimeRows, Saved int }

type HistoryDeletionImpact struct {
	Plan          HistoryDeletion
	Before, After HistoryViewCounts
}

func (s *ListeningSink) DeletionViewCounts() HistoryViewCounts {
	stations := make(map[string]bool)
	var count HistoryViewCounts
	for _, event := range s.StationOutcomes() {
		if event.Kind == StationTuneConfirmed {
			count.Tunes++
			stations[event.StationID] = true
		}
	}
	count.Stations = len(stations)
	count.Tracks = len(s.tracks)
	count.Media = len(s.previous.media) + len(s.MemorySink.media)
	count.TimeRows = len(s.timePersisted)
	count.Saved = len(s.savedTracks)
	return count
}

func (s *ListeningSink) PreviewDeletionImpact(window HistoryRange) (HistoryDeletionImpact, error) {
	plan, err := s.PreviewDeletion(window)
	if err != nil {
		return HistoryDeletionImpact{}, err
	}
	return s.previewDeletionImpact(plan)
}

func (s *ListeningSink) PreviewRetentionImpact(rule HistoryRetention, now time.Time) (HistoryDeletionImpact, error) {
	plan, err := s.PreviewRetention(rule, now)
	if err != nil {
		return HistoryDeletionImpact{}, err
	}
	return s.previewDeletionImpact(plan)
}

func (s *ListeningSink) previewDeletionImpact(plan HistoryDeletion) (HistoryDeletionImpact, error) {
	if plan.Count == 0 {
		counts := s.DeletionViewCounts()
		return HistoryDeletionImpact{plan, counts, counts}, nil
	}
	file, err := os.CreateTemp("", "dj-history-preview-")
	if err != nil {
		return HistoryDeletionImpact{}, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	digest := sha256.New()
	count, err := filterHistory(s.path, plan.match, digest, file)
	if err != nil {
		return HistoryDeletionImpact{}, err
	}
	var sum [32]byte
	copy(sum[:], digest.Sum(nil))
	if sum != plan.snapshot || count != plan.Count {
		return HistoryDeletionImpact{}, errors.New("listening history changed; review again")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return HistoryDeletionImpact{}, err
	}
	projected := &ListeningSink{MemorySink: NewMemorySink()}
	projected.readJournal(file)
	if err := projected.Err(); err != nil {
		return HistoryDeletionImpact{}, err
	}
	return HistoryDeletionImpact{plan, s.DeletionViewCounts(), projected.DeletionViewCounts()}, nil
}
