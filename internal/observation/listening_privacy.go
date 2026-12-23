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
	window   HistoryRange
}

func (r HistoryRange) match(record listeningRecord) bool {
	inside := func(t time.Time) bool { return !t.Before(r.From) && t.Before(r.Until) }
	return r.Stations && record.Station != nil && record.Station.Kind == StationTuneConfirmed && inside(record.Station.ObservedAt) ||
		r.Media && record.Media != nil && inside(record.Media.ObservedAt) ||
		r.Tracks && record.Track != nil && inside(record.Track.PlayedAt)
}

func (s *ListeningSink) PreviewDeletion(window HistoryRange) (HistoryDeletion, error) {
	if s.path == "" {
		return HistoryDeletion{}, errors.New("history is unavailable")
	}
	plan := HistoryDeletion{window: window}
	digest := sha256.New()
	n, err := filterHistory(s.path, window, digest, io.Discard)
	copy(plan.snapshot[:], digest.Sum(nil))
	plan.Count = n
	return plan, err
}

func (s *ListeningSink) ApplyDeletion(plan HistoryDeletion) error {
	if s.path == "" || plan.Count == 0 {
		return errors.New("no reviewed listening entries to delete")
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
	count, err := filterHistory(s.path, plan.window, digest, writer)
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

func filterHistory(path string, window HistoryRange, digest hash.Hash, output io.Writer) (int, error) {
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
			if valid && window.match(record) {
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
