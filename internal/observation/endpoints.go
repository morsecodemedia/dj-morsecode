package observation

import (
	"maps"
	"slices"
	"strings"
	"time"
)

type EndpointOutcome struct {
	StationID string
	Address   string
	Status    string
	At        time.Time
	Startup   time.Duration
	Recovered bool `json:",omitempty"`
}

func (s *ListeningSink) applyEndpoint(event EndpointOutcome) {
	if relevantEndpointOutcome(event.Status) {
		if s.endpointRecent == nil {
			s.endpointRecent = make(map[string]map[string][]EndpointOutcome)
		}
		records := s.endpointRecent[event.StationID]
		if records == nil {
			records = make(map[string][]EndpointOutcome)
			s.endpointRecent[event.StationID] = records
		}
		prior := records[event.Address]
		if len(prior) >= 20 {
			prior = prior[1:]
		}
		records[event.Address] = append(prior, event)
	}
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

func (s *ListeningSink) RecentEndpointOutcomes(stationID string) []EndpointOutcome {
	if s == nil {
		return nil
	}
	var events []EndpointOutcome
	for _, streak := range s.endpointRecent[stationID] {
		events = append(events, streak...)
	}
	slices.SortStableFunc(events, func(a, b EndpointOutcome) int { return a.At.Compare(b.At) })
	return events
}

func (s *ListeningSink) EndpointStations() []string {
	return slices.Sorted(maps.Keys(s.endpoints))
}

func (s *ListeningSink) EndpointOutcomes(stationID string) map[string]EndpointOutcome {
	return maps.Clone(s.endpoints[stationID])
}

func relevantEndpointOutcome(status string) bool {
	return status == "playing" || strings.HasSuffix(status, " timeout") || strings.Contains(status, " load failed:") || strings.HasPrefix(status, "interrupted ")
}

type EndpointReliability struct {
	Started, Failed, Dropouts, Timed, Recovered int
	MeanStartup                                 time.Duration
}

func (s *ListeningSink) EndpointReliability(stationID, address string) EndpointReliability {
	var value EndpointReliability
	for _, event := range s.endpointRecent[stationID][address] {
		switch {
		case event.Status == "playing":
			value.Started++
			if event.Recovered {
				value.Recovered++
			}
			if event.Startup > 0 {
				value.Timed++
				value.MeanStartup += event.Startup
			}
		case strings.HasPrefix(event.Status, "interrupted "):
			value.Dropouts++
		default:
			value.Failed++
		}
	}
	if value.Timed > 0 {
		value.MeanStartup /= time.Duration(value.Timed)
	}
	return value
}
