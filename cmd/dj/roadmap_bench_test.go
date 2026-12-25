package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func BenchmarkStartupState(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "queue.json")
	items := make([]source.MediaItem, 10000)
	for i := range items {
		items[i] = roadmapMedia(fmt.Sprintf("song-%05d.flac", i))
	}
	if err := saveStateJSON(path, queueState{Upcoming: items}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if state, err := readQueueState(path); err != nil || len(state.Upcoming) != len(items) {
			b.Fatal(err)
		}
	}
}

func BenchmarkLibrarySearch(b *testing.B) {
	picker := libraryPicker{Query: "artist 099"}
	for i := range 50000 {
		item := roadmapMedia(fmt.Sprintf("song-%05d.flac", i))
		item.Artist = fmt.Sprintf("Artist %03d", i%1000)
		picker.Items = append(picker.Items, item)
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(picker.matches()) == 0 {
			b.Fatal("no matches")
		}
	}
}

func BenchmarkQueueGroupEdit(b *testing.B) {
	m := model{MediaQueue: make([]source.MediaItem, 10000)}
	for i := range m.MediaQueue {
		m.MediaQueue[i] = roadmapMedia(fmt.Sprintf("song-%05d.flac", i))
		m.MediaQueue[i].QueueGroup = fmt.Sprint(i / 12)
	}
	b.ReportAllocs()
	for b.Loop() {
		if len(m.editQueueGroup(5000, "}").MediaQueue) != 10000 {
			b.Fatal("queue size changed")
		}
	}
}

func BenchmarkLongHistory(b *testing.B) {
	now := time.Now()
	entries := make([]history.Entry, 100000)
	for i := range entries {
		entries[i] = history.Entry{Kind: history.KindTrack, Artist: strings.Repeat("artist", i%5+1), Title: "Song", StationID: "station", PlayedAt: now.Add(-time.Duration(i) * time.Minute)}
	}
	b.ReportAllocs()
	for b.Loop() {
		if history.CalculateTrends(entries, now.AddDate(0, 0, -30), now).Tracks == 0 {
			b.Fatal("no trends")
		}
	}
}
