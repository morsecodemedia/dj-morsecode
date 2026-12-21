package observation

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestListeningSinkReopensHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dj-morsecode", "listening-history.jsonl")
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	newSession := func() (*ListeningSink, *Service) {
		sink := openListeningSink(path)
		recorder := newRecorderWithClock(func() time.Time {
			now = now.Add(time.Second)
			return now
		})
		return sink, NewService(recorder, sink)
	}
	item := source.MediaItem{
		Kind:   source.MediaVideo,
		Ref:    source.ItemRef{Source: source.Source{Kind: source.KindYouTube}, ID: "video", Name: "A song"},
		Artist: "An artist",
		Title:  "A song",
	}

	_, first := newSession()
	for _, event := range []struct {
		kind StationKind
		id   string
	}{
		{StationTuneRequested, "one"},
		{StationTuneConfirmed, "one"},
		{StationTuneFailed, "two"},
	} {
		if _, recorded, err := first.ObserveStation(event.kind, event.id); !recorded || err != nil {
			t.Fatalf("observe station: recorded=%v, err=%v", recorded, err)
		}
	}
	original, recorded, err := first.ObserveMedia(item)
	if !recorded || err != nil {
		t.Fatalf("observe first play: recorded=%v, err=%v", recorded, err)
	}
	if _, recorded, err := first.ObserveMedia(item); recorded || err != nil {
		t.Fatalf("duplicate tick: recorded=%v, err=%v", recorded, err)
	}

	sink, second := newSession()
	stations, media, _ := sink.ListeningObservations()
	if sink.Err() != nil || len(stations) != 2 || stations[0].StationID != "one" ||
		stations[1].Kind != StationTuneFailed || stations[1].StationID != "two" ||
		len(media) != 1 || media[0].Item != item || !media[0].ObservedAt.Equal(original.ObservedAt) {
		t.Fatalf("reopened history: stations=%+v, media=%+v, err=%v", stations, media, sink.Err())
	}
	if len(sink.Stations()) != 0 || len(sink.Media()) != 0 {
		t.Fatal("saved history leaked into session observations")
	}

	if _, recorded, err := second.ObserveMedia(item); !recorded || err != nil {
		t.Fatalf("revisit after restart: recorded=%v, err=%v", recorded, err)
	}
	if _, recorded, err := second.ObserveStation(StationTuneConfirmed, "one"); !recorded || err != nil {
		t.Fatalf("revisit station: recorded=%v, err=%v", recorded, err)
	}
	if _, recorded, err := second.ObserveMedia(item); !recorded || err != nil {
		t.Fatalf("revisit after radio: recorded=%v, err=%v", recorded, err)
	}
	reopened, _ := newSession()
	stations, media, _ = reopened.ListeningObservations()
	if len(stations) != 3 || len(media) != 3 || !media[2].ObservedAt.After(media[1].ObservedAt) {
		t.Fatalf("saved revisits: stations=%+v, media=%+v", stations, media)
	}
}

func TestListeningSinkRecoversAfterPartialWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	event := StationObservation{Kind: StationTuneConfirmed, StationID: "one", ObservedAt: time.Now()}
	if err := openListeningSink(path).RecordStation(event); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("\n{\"station\":"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	sink := openListeningSink(path)
	event.StationID = "two"
	if err := sink.RecordStation(event); err != nil {
		t.Fatal(err)
	}
	sink = openListeningSink(path)
	stations, _, _ := sink.ListeningObservations()
	if sink.Err() == nil || len(stations) != 2 || stations[0].StationID != "one" || stations[1].StationID != "two" {
		t.Fatalf("recovered history: stations=%+v, err=%v", stations, sink.Err())
	}
}

func TestListeningSinkKeepsSessionHistoryOnWriteFailure(t *testing.T) {
	sink := openListeningSink(t.TempDir())
	event := StationObservation{Kind: StationTuneConfirmed, StationID: "one", ObservedAt: time.Now()}
	if err := sink.RecordStation(event); err == nil {
		t.Fatal("expected an error writing to a directory")
	}
	stations, _, _ := sink.ListeningObservations()
	if len(stations) != 1 || sink.Err() == nil {
		t.Fatalf("session history: stations=%+v, err=%v", stations, sink.Err())
	}
}
