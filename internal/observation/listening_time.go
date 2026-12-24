package observation

import "time"

// ListeningTime records sampled wall time, grouped by local day and source.
type ListeningTime struct {
	Day       time.Time
	StationID string
	MediaKind string
	Audible   time.Duration
	Paused    time.Duration
	Buffering time.Duration
}

type timeSource struct {
	Day       time.Time
	StationID string
	MediaKind string
}

func (s *ListeningSink) RecordListeningTime(entry ListeningTime) {
	if s.Paused {
		return
	}
	key := timeSource{entry.Day, entry.StationID, entry.MediaKind}
	s.addListeningTime(&s.timePending, key, entry)
}

func (s *ListeningSink) addListeningTime(totals *map[timeSource]ListeningTime, key timeSource, entry ListeningTime) {
	if *totals == nil {
		*totals = make(map[timeSource]ListeningTime)
	}
	total := (*totals)[key]
	total.Day, total.StationID, total.MediaKind = key.Day, key.StationID, key.MediaKind
	total.Audible += entry.Audible
	total.Paused += entry.Paused
	total.Buffering += entry.Buffering
	(*totals)[key] = total
}

func (s *ListeningSink) FlushListeningTime() error {
	for key, entry := range s.timePending {
		if err := s.save(listeningRecord{Time: &entry}); err != nil {
			return err
		}
		s.addListeningTime(&s.timePersisted, key, entry)
		delete(s.timePending, key)
	}
	return nil
}

func (s *ListeningSink) ListeningTimes() []ListeningTime {
	result := make([]ListeningTime, 0, len(s.timePersisted)+len(s.timePending))
	for _, totals := range []map[timeSource]ListeningTime{s.timePersisted, s.timePending} {
		for _, entry := range totals {
			result = append(result, entry)
		}
	}
	return result
}
