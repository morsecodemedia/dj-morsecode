package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func TestPreferredRecoveryEndpointsCooldownAndUserPreference(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	defaults := []string{"primary", "backup-a", "backup-b"}
	events := []observation.EndpointOutcome{
		{StationID: "s", Address: "primary", Status: "startup load failed: x", At: now.Add(-8 * time.Minute)},
		{StationID: "s", Address: "primary", Status: "startup timeout", At: now.Add(-7 * time.Minute)},
		{StationID: "s", Address: "primary", Status: "interrupted stream", At: now.Add(-6 * time.Minute)},
		{StationID: "s", Address: "backup-a", Status: "playing", At: now.Add(-5 * time.Minute)},
		{StationID: "s", Address: "backup-a", Status: "playing", At: now.Add(-4 * time.Minute)},
	}
	got := preferredRecoveryEndpoints("s", defaults, "", true, events, now)
	if !reflect.DeepEqual(got, []string{"backup-a", "primary", "backup-b"}) {
		t.Fatalf("temporary order: %v", got)
	}
	expired := preferredRecoveryEndpoints("s", defaults, "", true, events, now.Add(11*time.Minute))
	if !reflect.DeepEqual(expired, defaults) {
		t.Fatalf("expired order: %v", expired)
	}
	preferred := preferredRecoveryEndpoints("s", defaults, "backup-b", true, events, now)
	if !reflect.DeepEqual(preferred, []string{"backup-b", "primary", "backup-a"}) {
		t.Fatalf("explicit preference did not win: %v", preferred)
	}
}
