package observation

import (
	"slices"
	"time"
)

// EndpointTrendWindow describes one recent-history window for an endpoint.
type EndpointTrendWindow struct {
	Since, Until time.Time
	EndpointReliability
}

// EndpointTrend is a read-only endpoint summary with comparable recent windows.
type EndpointTrend struct {
	StationID, Address string
	Windows            []EndpointTrendWindow
}

// EndpointHealthTrends returns endpoint reliability over trailing windows
// ending at until. A nil or empty window set produces no trends.
func (s *ListeningSink) EndpointHealthTrends(stationID string, until time.Time, windows []time.Duration) []EndpointTrend {
	if len(windows) == 0 {
		return nil
	}
	addresses := make([]string, 0, len(s.endpointRecent[stationID]))
	for address := range s.endpointRecent[stationID] {
		addresses = append(addresses, address)
	}
	slices.Sort(addresses)
	result := make([]EndpointTrend, 0, len(addresses))
	for _, address := range addresses {
		trend := EndpointTrend{StationID: stationID, Address: address}
		for _, width := range windows {
			if width <= 0 {
				continue
			}
			since := until.Add(-width)
			var stats EndpointReliability
			for _, event := range s.endpointRecent[stationID][address] {
				if event.At.Before(since) || event.At.After(until) {
					continue
				}
				switch {
				case event.Status == "playing":
					stats.Started++
					if event.Recovered {
						stats.Recovered++
					}
					if event.Startup > 0 {
						stats.Timed++
						stats.MeanStartup += event.Startup
					}
				case len(event.Status) >= len("interrupted ") && event.Status[:len("interrupted ")] == "interrupted ":
					stats.Dropouts++
				default:
					stats.Failed++
				}
			}
			if stats.Timed > 0 {
				stats.MeanStartup /= time.Duration(stats.Timed)
			}
			trend.Windows = append(trend.Windows, EndpointTrendWindow{Since: since, Until: until, EndpointReliability: stats})
		}
		result = append(result, trend)
	}
	return result
}
