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

// ListeningSink keeps raw session observations in memory and saves the
// observations used by listening history and station health to an append-only file.
type ListeningSink struct {
	SessionID       string
	HistoryRevision uint64
	Paused          bool
	*MemorySink

	path           string
	previous       MemorySink
	tracks         []RadioTrackListen
	savedTracks    map[[2]string]SavedTrack
	intentChoices  []IntentChoice
	endpoints      map[string]map[string]EndpointOutcome
	endpointRecent map[string]map[string][]EndpointOutcome
	timePending    map[timeSource]ListeningTime
	timePersisted  map[timeSource]ListeningTime
	err            error
}

type listeningRecord struct {
	Time         *ListeningTime      `json:"time,omitempty"`
	Endpoint     *EndpointOutcome    `json:"endpoint,omitempty"`
	Station      *StationObservation `json:"station,omitempty"`
	Media        *MediaObservation   `json:"media,omitempty"`
	Track        *RadioTrackListen   `json:"track,omitempty"`
	SavedTrack   *savedTrackChange   `json:"saved_track,omitempty"`
	IntentChoice *IntentChoice       `json:"intent_choice,omitempty"`
}

func OpenUserListeningSink() *ListeningSink {
	dir, err := os.UserConfigDir()
	if err != nil {
		return &ListeningSink{MemorySink: NewMemorySink(), err: err}
	}

	return openListeningSink(filepath.Join(dir, "dj-morsecode", "listening-history.jsonl"))
}

func openListeningSink(path string) *ListeningSink {
	sink := &ListeningSink{MemorySink: NewMemorySink(), path: path}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return sink
	}
	if err != nil {
		sink.err = fmt.Errorf("open listening history: %w", err)
		return sink
	}
	defer file.Close()

	if !sink.restoreCheckpoint(file) {
		sink.readJournal(file)
	}
	return sink
}

func (sink *ListeningSink) readJournal(file io.Reader) {
	reader := bufio.NewReaderSize(file, 128<<10)
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			// Keep support for large records written by older versions.
			start := append([]byte(nil), line...)
			line, err = reader.ReadBytes('\n')
			line = append(start, line...)
		}
		if len(bytes.TrimSpace(line)) > 0 {
			record, valid := decodeListeningRecord(line)
			if !valid {
				sink.err = errors.New("skipped unreadable listening history data")
			} else {
				sink.addPersisted(record)
			}
		}
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			sink.err = fmt.Errorf("read listening history: %w", err)
			return
		}
	}
}

func decodeListeningRecord(line []byte) (listeningRecord, bool) {
	var record listeningRecord
	err := json.Unmarshal(line, &record)
	return record, err == nil
}

func (s *ListeningSink) addPersisted(record listeningRecord) {
	switch {
	case record.Time != nil:
		entry := *record.Time
		s.addListeningTime(&s.timePersisted, timeSource{entry.Day, entry.StationID, entry.MediaKind, entry.SessionID, entry.Program, entry.DJSet}, entry)
	case record.Station != nil && isTuneOutcome(record.Station.Kind):
		s.previous.stations = append(s.previous.stations, *record.Station)
	case record.Endpoint != nil:
		s.applyEndpoint(*record.Endpoint)
	case record.Media != nil:
		s.previous.media = append(s.previous.media, *record.Media)
	case record.SavedTrack != nil:
		s.applySavedTrack(*record.SavedTrack)
	case record.IntentChoice != nil:
		s.intentChoices = append(s.intentChoices, *record.IntentChoice)
	case record.Track != nil:
		s.tracks = append(s.tracks, *record.Track)
	}
}

func (s *ListeningSink) ListeningObservations() ([]StationObservation, []MediaObservation, []RadioTrackListen) {
	return s.StationOutcomes(),
		append(s.previous.Media(), s.media...),
		s.RadioListens()
}

func (s *ListeningSink) RadioListens() []RadioTrackListen {
	return append([]RadioTrackListen(nil), s.tracks...)
}

func (s *ListeningSink) StationOutcomes() []StationObservation {
	outcomes := s.previous.Stations()
	for _, event := range s.stations {
		if isTuneOutcome(event.Kind) {
			outcomes = append(outcomes, event)
		}
	}
	return outcomes
}

func isTuneOutcome(kind StationKind) bool {
	return kind == StationTuneConfirmed || kind == StationTuneFailed
}

func (s *ListeningSink) RecordRadioListen(event RadioTrackListen) error {
	if s.Paused {
		return nil
	}
	s.HistoryRevision++
	event.SessionID = s.SessionID
	s.tracks = append(s.tracks, event)
	return s.save(listeningRecord{Track: &event})
}

func (s *ListeningSink) Err() error {
	return s.err
}

func (s *ListeningSink) RecordStation(event StationObservation) error {
	if event.Kind == StationTuneConfirmed {
		if s.Paused {
			return nil
		}
		s.HistoryRevision++
	}
	event.SessionID = s.SessionID
	s.MemorySink.RecordStation(event)
	if !isTuneOutcome(event.Kind) {
		return nil
	}
	return s.save(listeningRecord{Station: &event})
}

func (s *ListeningSink) RecordMedia(event MediaObservation) error {
	if s.Paused {
		return nil
	}
	s.HistoryRevision++
	event.SessionID = s.SessionID
	s.MemorySink.RecordMedia(event)
	return s.save(listeningRecord{Media: &event})
}

func (s *ListeningSink) save(record listeningRecord) error {
	if s.path == "" {
		return s.err
	}
	if err := appendListeningRecord(s.path, record); err != nil {
		s.err = fmt.Errorf("save listening history: %w", err)
		return s.err
	}
	return nil
}

func appendListeningRecord(path string, record listeningRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unlock, err := lockJournal(path)
	if err != nil {
		return err
	}
	defer unlock()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}

	// Start with a newline so a later append survives an interrupted write.
	// Append each record with one write so separate writers cannot interleave it.
	_, err = file.Write(append([]byte{'\n'}, data...))
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}
