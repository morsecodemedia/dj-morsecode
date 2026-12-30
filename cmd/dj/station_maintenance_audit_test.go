package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestScheduledStationAuditTracksTransitionsWithoutExposingURLs(t *testing.T) {
	setStationImportConfig(t)
	stations := []radio.Station{{ID: "test", StreamURL: "https://example.test/private"}}
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	calls := 0
	probe := func(context.Context, string) (stationProbe, error) {
		calls++
		if calls == 1 {
			return stationProbe{}, errors.New("provider private response")
		}
		return stationProbe{FinalURL: "https://new.example.test/hidden?token=secret", PermanentRedirect: true}, nil
	}
	var out bytes.Buffer
	for _, step := range []struct {
		at       time.Time
		expected string
		calls    int
	}{
		{now, "newly unreachable", 1},
		{now.Add(30 * time.Minute), "Checked 0 of 0", 1},
		{now.Add(time.Hour), "recovered", 2},
		{now.Add(25 * time.Hour), "Checked 1 of 1", 3},
	} {
		out.Reset()
		if err := auditDueStationEndpoints(t.Context(), stations, &out, step.at, probe); err != nil {
			t.Fatal(err)
		}
		if calls != step.calls || !strings.Contains(out.String(), step.expected) ||
			strings.Contains(out.String(), "private") || strings.Contains(out.String(), "secret") {
			t.Fatalf("calls = %d, output %q", calls, out.String())
		}
		if calls == 2 && !strings.Contains(out.String(), "permanent redirect") {
			t.Fatalf("missing redirect: %s", &out)
		}
	}
}
