package observation

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const maxImportedJournal = 32 << 20

// ImportListeningHistory merges the reviewed kinds and date range from a local
// DJ journal. Only station confirmations, media observations, and radio tracks
// can be transferred through this path.
func (s *ListeningSink) ImportListeningHistory(input io.Reader, window HistoryRange, apply bool) (int, error) {
	if s.path == "" || !window.From.Before(window.Until) {
		return 0, errors.New("invalid destination or history window")
	}
	raw, err := io.ReadAll(io.LimitReader(input, maxImportedJournal+1))
	if err != nil {
		return 0, err
	}
	if len(raw) > maxImportedJournal {
		return 0, errors.New("source journal exceeds the import size limit")
	}
	candidates := make(map[string]bool)
	var order []string
	for line := range bytes.Lines(raw) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		record, valid := decodeListeningRecord(line)
		if !valid {
			return 0, errors.New("source contains unreadable journal data")
		}
		record = listeningImportRecord(record)
		if !window.match(record) {
			continue
		}
		key, err := json.Marshal(record)
		if err != nil {
			return 0, err
		}
		if !candidates[string(key)] {
			candidates[string(key)] = true
			order = append(order, string(key))
		}
	}
	if len(order) == 0 {
		return 0, nil
	}
	if apply {
		if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
			return 0, err
		}
		unlock, err := lockJournal(s.path)
		if err != nil {
			return 0, err
		}
		defer unlock()
	}
	var destination io.Writer = io.Discard
	var tmp *os.File
	if apply {
		tmp, err = os.CreateTemp(filepath.Dir(s.path), ".history-import-*")
		if err != nil {
			return 0, err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		destination = tmp
	}
	out := bufio.NewWriter(destination)
	if err := copyImportDestination(s.path, candidates, out); err != nil {
		return 0, err
	}
	count := 0
	for _, key := range order {
		if candidates[key] {
			count++
			if _, err := fmt.Fprintln(out, key); err != nil {
				return 0, err
			}
		}
	}
	if !apply || count == 0 {
		return count, nil
	}
	if err := out.Flush(); err != nil {
		return 0, err
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return 0, err
	}
	return count, nil
}

func listeningImportRecord(record listeningRecord) listeningRecord {
	switch {
	case record.Station != nil && record.Station.Kind == StationTuneConfirmed && record.Station.StationID != "":
		return listeningRecord{Station: record.Station}
	case record.Media != nil && record.Media.Item.Valid():
		return listeningRecord{Media: record.Media}
	case record.Track != nil && record.Track.StationID != "" && record.Track.Artist != "" && record.Track.Title != "":
		return listeningRecord{Track: record.Track}
	default:
		return listeningRecord{}
	}
}

func copyImportDestination(path string, candidates map[string]bool, output io.Writer) error {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			if record, valid := decodeListeningRecord(line); valid {
				key, err := json.Marshal(listeningImportRecord(record))
				if err != nil {
					return err
				}
				delete(candidates, string(key))
			}
			if _, err := output.Write(line); err != nil {
				return err
			}
			if line[len(line)-1] != '\n' {
				if _, err := io.WriteString(output, "\n"); err != nil {
					return err
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
