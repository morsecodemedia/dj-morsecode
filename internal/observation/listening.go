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
	*MemorySink

	path          string
	previous      MemorySink
	tracks        []RadioTrackListen
	savedTracks   map[[2]string]SavedTrack
	intentChoices []IntentChoice
	endpoints     map[string]map[string]EndpointOutcome
	err           error
}

type listeningRecord struct {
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

	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var record listeningRecord
			if decodeErr := json.Unmarshal(line, &record); decodeErr != nil {
				sink.err = errors.New("skipped unreadable listening history data")
			} else if record.Station != nil && isTuneOutcome(record.Station.Kind) {
				sink.previous.RecordStation(*record.Station)
			} else if record.Endpoint != nil {
				sink.applyEndpoint(*record.Endpoint)
			} else if record.Media != nil {
				sink.previous.RecordMedia(*record.Media)
			} else if record.SavedTrack != nil {
				sink.applySavedTrack(*record.SavedTrack)
			} else if record.IntentChoice != nil {
				sink.intentChoices = append(sink.intentChoices, *record.IntentChoice)
			} else if record.Track != nil {
				sink.tracks = append(sink.tracks, *record.Track)
			}
		}
		if errors.Is(err, io.EOF) {
			return sink
		}
		if err != nil {
			sink.err = fmt.Errorf("read listening history: %w", err)
			return sink
		}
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
