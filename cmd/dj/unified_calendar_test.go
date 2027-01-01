package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type agendaVideoFixture struct{ t *testing.T }

func (f agendaVideoFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.t.Helper()
	if req.URL.Host != "youtube.googleapis.com" || req.URL.Path != "/youtube/v3/videos" ||
		req.Header.Get("X-Goog-Api-Key") != "fixture-key" || req.URL.Query().Has("key") {
		f.t.Fatalf("unexpected request route or authorization")
	}
	body := `{"items":[{"id":"aaaaaaaaaaa","snippet":{"liveBroadcastContent":"upcoming"},"liveStreamingDetails":{"scheduledStartTime":"2026-12-28T20:00:00Z"}},{"id":"bbbbbbbbbbb","snippet":{"liveBroadcastContent":"live"},"liveStreamingDetails":{"actualStartTime":"2026-12-28T17:00:00Z"}},{"id":"ccccccccccc","liveStreamingDetails":{"actualStartTime":"2026-12-28T14:00:00Z","actualEndTime":"2026-12-28T16:00:00Z"}}]}`
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestCalendarYouTubeMetadataPreservesManualEventAndReportsOmissions(t *testing.T) {
	now := time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)
	ids := []string{"aaaaaaaaaaa", "bbbbbbbbbbb", "ccccccccccc", "ddddddddddd"}
	metadata, err := fetchAgendaVideoBatch(t.Context(), &http.Client{Transport: agendaVideoFixture{t}}, "fixture-key", ids, now)
	if err != nil {
		t.Fatal(err)
	}
	manual := agendaYouTubeEvent{Title: "Manual event", Host: "Host", Start: now, End: now.Add(time.Hour)}
	for i, want := range []string{"rescheduled", "live", "ended", "unavailable"} {
		id := ids[i]
		row := projectAgendaVideo(id, manual, metadata[id], now)
		if row.VideoStatus != want || row.Title != manual.Title || row.Cancelled || row.ID != id {
			t.Fatalf("status %q: %+v", want, row)
		}
		if i == 0 && (!row.Start.Equal(now.Add(2*time.Hour)) || row.End.Sub(row.Start) != time.Hour || !row.OriginalStart.Equal(now)) {
			t.Fatalf("wrong moved interval: %+v", row)
		}
		if i == 3 && !row.Start.Equal(manual.Start) {
			t.Fatalf("missing video overwrote a saved event: %+v", row)
		}
		if stale := projectAgendaVideo(id, manual, metadata[id], now.Add(25*time.Hour)); stale.VideoStatus != "saved time" || !stale.Start.Equal(manual.Start) {
			t.Fatalf("wrong offline fallback: %+v", stale)
		}
	}
}

func TestUnifiedCalendarLoadsAllSourcesAndFiltersHost(t *testing.T) {
	setStationImportConfig(t)
	t.Setenv(agendaVideoKeyEnv, "")
	now := time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)
	cfg := func(name string) string {
		t.Helper()
		path, err := appConfigPath(name)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	put := func(path string, value any) {
		t.Helper()
		if err := saveStateJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	station := radio.Station{ID: "fixture-unified", Name: "Calendar station", StreamURL: "https://fixture.example/radio", ScheduleURL: "https://fixture.example/schedule"}
	put(cfg("stations.json"), []radio.Station{station})
	cache, err := scheduleCachePath(station.ScheduleURL, true)
	if err != nil {
		t.Fatal(err)
	}
	put(cache, cachedRadioSchedule{Checked: now, Data: stationSchedule{Programs: []radioProgram{
		{Title: "Radio fixture", Presenter: "Radio host", Start: now.Add(-time.Minute), End: now.Add(time.Hour)},
	}}})
	put(cfg(agendaYouTubeFile), map[string]agendaYouTubeEvent{"aaaaaaaaaaa": {Title: "Video fixture", Host: "Video host", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour)}})
	put(cfg(broadcastPlansFile), map[string]broadcastPlan{"Draft": {Title: "Draft fixture", Start: now.Add(2 * time.Hour), End: now.Add(3 * time.Hour)}})
	m := model{Width: 90, Height: 30, ShowCalendar: showCalendar{Open: true, Agenda: &unifiedCalendar{date: now, rangeName: "day"}}}
	m, cmd := m.loadUnifiedCalendar(false, "", now)
	m = m.receiveUnifiedCalendar(cmd().(unifiedCalendarLoaded))
	if len(m.ShowCalendar.Agenda.rows) != 3 || !strings.Contains(m.renderUnifiedCalendar(now), "On air · Radio fixture") {
		t.Fatalf("missing agenda rows: %s", m.renderUnifiedCalendar(now))
	}
	plan, err := m.preparePlaySchedule(now)
	if err != nil || len(plan.Slots) != 1 || !plan.Skipped[0] {
		t.Fatalf("unfollowed radio must require lineup approval: %+v %v", plan, err)
	}
	m.ShowCalendar.Agenda.host = "video host"
	m, cmd = m.loadUnifiedCalendar(false, "", now)
	m = m.receiveUnifiedCalendar(cmd().(unifiedCalendarLoaded))
	next, _ := m.updateUnifiedCalendar(tea.KeyMsg{Type: tea.KeyEnter}, now)
	output := next.(model).renderUnifiedCalendar(now)
	if len(m.ShowCalendar.Agenda.rows) != 1 || !strings.Contains(output, "Host · Video host") {
		t.Fatalf("unexpected host filter or details: %s", output)
	}
}

func TestCalendarMoveAndCancelOneArmedAiring(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now().Truncate(time.Second)
	prior := broadcastAiring{Plan: "Weekly", Title: "Fixture", Status: "scheduled", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Artifact: "broadcast-audio-test"}
	other := prior
	other.Start, other.End = now.Add(3*time.Hour), now.Add(4*time.Hour)
	key, otherKey := broadcastAiringKey(prior), broadcastAiringKey(other)
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, map[string]broadcastAiring{key: prior, otherKey: other}); err != nil {
		t.Fatal(err)
	}
	row := agendaEntry{ID: "broadcast:" + key, BroadcastStatus: "scheduled", Start: prior.Start, End: prior.End}
	if err := editCalendarAiring(row, "move", other.Start.Format(time.RFC3339), now); err == nil {
		t.Fatal("conflicting move accepted")
	}
	start := now.Add(5 * time.Hour)
	if err := editCalendarAiring(row, "move", start.Format(time.RFC3339), now); err != nil {
		t.Fatal(err)
	}
	if err := editCalendarAiring(row, "cancel", "yes", now); err == nil {
		t.Fatal("stale cancellation accepted")
	}
	moved := prior
	moved.Start, moved.End = start, start.Add(time.Hour)
	movedKey := broadcastAiringKey(moved)
	row.ID, row.Start, row.End = "broadcast:"+movedKey, moved.Start, moved.End
	if err := editCalendarAiring(row, "cancel", "yes", now); err != nil {
		t.Fatal(err)
	}
	state, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil || state[key].Status != "rescheduled" || state[movedKey].Status != "canceled" ||
		state[movedKey].Artifact != prior.Artifact || state[otherKey].Status != "scheduled" {
		t.Fatalf("unexpected state: %+v %v", state, err)
	}
}
