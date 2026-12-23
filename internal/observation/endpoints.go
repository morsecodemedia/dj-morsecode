package observation

import (
	"maps"
	"slices"
	"time"
)

type EndpointOutcome struct {
	StationID string
	Address   string
	Status    string
	At        time.Time
}

func (s *ListeningSink) applyEndpoint(event EndpointOutcome) {
	if s.endpoints == nil {
		s.endpoints = make(map[string]map[string]EndpointOutcome)
	}
	byAddress := s.endpoints[event.StationID]
	if byAddress == nil {
		byAddress = make(map[string]EndpointOutcome)
		s.endpoints[event.StationID] = byAddress
	}
	if previous, ok := byAddress[event.Address]; !ok || !event.At.Before(previous.At) {
		byAddress[event.Address] = event
	}
}

func (s *ListeningSink) RecordEndpoint(event EndpointOutcome) {
	if s.Paused && event.Status == "playing" {
		return
	}
	s.applyEndpoint(event)
	_ = s.save(listeningRecord{Endpoint: &event})
}

func (s *ListeningSink) EndpointStations() []string {
	return slices.Sorted(maps.Keys(s.endpoints))
}

func (s *ListeningSink) EndpointOutcomes(stationID string) map[string]EndpointOutcome {
	return maps.Clone(s.endpoints[stationID])
}
