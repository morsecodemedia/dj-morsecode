package observation

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func TestRadioListeningPersistsOnceAtThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	sink := openListeningSink(path)
	start := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "The Artist", Title: "A Song"}
	var tracker RadioListening

	for second := 0; second <= 40; second++ {
		if second == 10 {
			item.Title = "“A SONG”"
		}
		event, qualified := tracker.Sample("station", item, true, start.Add(time.Duration(second)*time.Second))
		if qualified != (second == 30) {
			t.Fatalf("qualified=%v at second %d", qualified, second)
		}
		if qualified {
			if err := sink.RecordRadioListen(event); err != nil {
				t.Fatal(err)
			}
		}
	}

	sink = openListeningSink(path)
	_, _, tracks := sink.ListeningObservations()
	if sink.Err() != nil || len(tracks) != 1 || tracks[0].StationID != "station" ||
		tracks[0].Artist != "The Artist" || tracks[0].Title != item.Title || !tracks[0].PlayedAt.Equal(start) {
		t.Fatalf("reopened tracks = %+v, err = %v", tracks, sink.Err())
	}
}

func TestRadioListeningSkipsUnverifiedIntervals(t *testing.T) {
	track := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Artist", Title: "Song"}
	for _, test := range []struct {
		name      string
		interrupt func(*RadioListening, time.Time)
	}{
		{"inaudible", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("station", track, false, at)
		}},
		{"blank metadata", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("station", metadata.PlaybackItem{}, true, at)
		}},
		{"incomplete identity", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("station", metadata.PlaybackItem{Type: metadata.PlaybackTrack, Title: "Song"}, true, at)
		}},
		{"transport change between ticks", func(tracker *RadioListening, _ time.Time) {
			tracker.Interrupt()
		}},
		{"no samples during a stall", func(_ *RadioListening, _ time.Time) {}},
	} {
		t.Run(test.name, func(t *testing.T) {
			start := time.Unix(1000, 0)
			var tracker RadioListening
			for second := 0; second <= 20; second++ {
				if _, ok := tracker.Sample("station", track, true, start.Add(time.Duration(second)*time.Second)); ok {
					t.Fatal("qualified before the interruption")
				}
			}
			test.interrupt(&tracker, start.Add(21*time.Second))
			resume := start.Add(time.Minute)
			for second := 0; second <= 10; second++ {
				event, ok := tracker.Sample("station", track, true, resume.Add(time.Duration(second)*time.Second))
				if ok != (second == 10) || (ok && !event.PlayedAt.Equal(start)) {
					t.Fatalf("qualified=%v after %d resumed seconds, event=%+v", ok, second, event)
				}
			}
		})
	}
}

func TestRadioListeningStartsFreshAfterAiringBoundary(t *testing.T) {
	track := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: "Artist", Title: "Song"}
	for _, test := range []struct {
		name      string
		interrupt func(*RadioListening, time.Time)
	}{
		{"station switch", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("elsewhere", track, true, at)
		}},
		{"retune", func(tracker *RadioListening, _ time.Time) {
			*tracker = RadioListening{}
		}},
		{"different track", func(tracker *RadioListening, at time.Time) {
			changed := track
			changed.Title = "Another Song"
			tracker.Sample("station", changed, true, at)
		}},
		{"ad", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("station", metadata.PlaybackItem{Type: metadata.PlaybackAdvertisement}, false, at)
		}},
		{"station ID", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("station", metadata.PlaybackItem{Type: metadata.PlaybackStationID}, false, at)
		}},
		{"program", func(tracker *RadioListening, at time.Time) {
			tracker.Sample("station", metadata.PlaybackItem{Type: metadata.PlaybackProgram}, false, at)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, firstLength := range []int{20, 30} {
				start := time.Unix(1000, 0)
				var tracker RadioListening
				for second := 0; second <= firstLength; second++ {
					tracker.Sample("station", track, true, start.Add(time.Duration(second)*time.Second))
				}
				test.interrupt(&tracker, start.Add(time.Duration(firstLength+1)*time.Second))
				start = start.Add(time.Duration(firstLength+2) * time.Second)
				for second := 0; second <= 30; second++ {
					event, ok := tracker.Sample("station", track, true, start.Add(time.Duration(second)*time.Second))
					if ok != (second == 30) || (ok && !event.PlayedAt.Equal(start)) {
						t.Fatalf("after initial %ds, qualified=%v on second %d, event=%+v", firstLength, ok, second, event)
					}
				}
			}
		})
	}
}
