package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestAgendaYouTubeSavesAndMovesOneAiring(t *testing.T) {
	setStationImportConfig(t)
	id := "1plPyJdXKIY"
	saved := []string{"save", "https://www.youtube.com/live/" + id + "?private=value",
		"2026-12-28T12:00:00+05:45", "2026-12-28T13:00:00+05:45", "First title"}
	var out bytes.Buffer
	if err := manageAgendaYouTube(saved, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	saved[1] = "https://youtu.be/" + id
	saved[2] = "2026-12-28T12:30:00+05:45"
	saved[4] = "Moved title"
	if err := manageAgendaYouTube(saved, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	if err := renderShowAgenda([]string{"2026-12-28", "day", "youtube"}, &out, now); err != nil {
		t.Fatal(err)
	}
	result := out.String()
	if !strings.Contains(result, "06:45 UTC") || !strings.Contains(result, "Moved title") ||
		strings.Contains(result, "First title") || strings.Contains(result, "private") || strings.Count(result, id) != 1 {
		t.Fatalf("unexpected agenda: %s", result)
	}
}

func TestShowAgendaExportKeepsIDsAfterReschedule(t *testing.T) {
	start := time.Date(2026, 12, 28, 19, 0, 0, 0, time.UTC)
	entry := agendaEntry{Kind: "youtube", Title: "Set, one", Source: "private organizer note", ID: "1plPyJdXKIY", Start: start, End: start.Add(time.Hour)}
	var a, b bytes.Buffer
	if err := writeShowAgendaICalendar(&a, []agendaEntry{entry}, start); err != nil {
		t.Fatal(err)
	}
	entry.Start, entry.End = entry.Start.Add(time.Hour), entry.End.Add(time.Hour)
	if err := writeShowAgendaICalendar(&b, []agendaEntry{entry}, start); err != nil {
		t.Fatal(err)
	}
	_, tail, _ := strings.Cut(a.String(), "UID:")
	uid, _, _ := strings.Cut(tail, "\r\n")
	if uid == "" || !strings.Contains(b.String(), "UID:"+uid+"\r\n") ||
		!strings.Contains(b.String(), "DTSTART:20261228T200000Z") ||
		!strings.Contains(b.String(), "URL:https://www.youtube.com/watch?v=1plPyJdXKIY") ||
		!strings.Contains(b.String(), `SUMMARY:Set\, one`) || strings.Contains(b.String(), "private") {
		t.Fatalf("unexpected export: %s", &b)
	}
}
