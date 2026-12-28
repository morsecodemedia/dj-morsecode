package observation

import (
	"testing"
	"time"
)

func TestEndpointHealthTrendsByRecentWindow(t *testing.T) {
	sink := &ListeningSink{MemorySink: NewMemorySink()}
	end := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, event := range []EndpointOutcome{
		{StationID: "station", Address: "https://backup", Status: "playing", At: end.Add(-90 * time.Minute), Startup: 2 * time.Second},
		{StationID: "station", Address: "https://backup", Status: "interrupted stream", At: end.Add(-30 * time.Minute)},
		{StationID: "station", Address: "https://backup", Status: "playing", At: end.Add(-10 * time.Minute), Startup: 4 * time.Second},
		{StationID: "station", Address: "https://backup", Status: "load failed: timeout", At: end.Add(-3 * time.Hour)},
	} {
		sink.applyEndpoint(event)
	}
	trends := sink.EndpointHealthTrends("station", end, []time.Duration{time.Hour, 2 * time.Hour})
	if len(trends) != 1 || len(trends[0].Windows) != 2 {
		t.Fatalf("unexpected trends: %+v", trends)
	}
	recent, broad := trends[0].Windows[0].EndpointReliability, trends[0].Windows[1].EndpointReliability
	if recent.Started != 1 || recent.Dropouts != 1 || recent.MeanStartup != 4*time.Second {
		t.Fatalf("recent window: %+v", recent)
	}
	if broad.Started != 2 || broad.Dropouts != 1 || broad.MeanStartup != 3*time.Second {
		t.Fatalf("broad window: %+v", broad)
	}
}
