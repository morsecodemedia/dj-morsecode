package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

type qualifiedRecordingReport struct {
	WindowStart, WindowEnd time.Time
	QualifiedListens       int
	DistinctRecordings     int
	DistinctArtists        int
	Recordings             []recordingReportRow
}

type recordingReportRow struct {
	ID, Artist, Title string
	sortName          string
	Plays             int
}

// reportQualifiedRecordings summarizes locally stored, qualified MusicBrainz
// recording history in the preceding window; it performs no network requests.
func reportQualifiedRecordings(listens []observation.RadioTrackListen, now time.Time, window time.Duration, out io.Writer) (qualifiedRecordingReport, error) {
	if window <= 0 {
		return qualifiedRecordingReport{}, fmt.Errorf("window must be positive")
	}
	report := qualifiedRecordingReport{WindowStart: now.Add(-window), WindowEnd: now}
	byID := make(map[string]recordingReportRow)
	artists := make(map[string]bool)
	for _, listen := range listens {
		id := strings.ToLower(strings.TrimSpace(listen.RecordingID))
		if listen.PlayedAt.Before(report.WindowStart) || listen.PlayedAt.After(now) || !recordingIDPattern.MatchString(id) {
			continue
		}
		report.QualifiedListens++
		row := byID[id]
		if row.ID == "" {
			row = recordingReportRow{ID: id, Artist: strings.TrimSpace(listen.Artist), Title: strings.TrimSpace(listen.Title)}
			row.sortName = strings.ToLower(row.Artist + "\x00" + row.Title)
		}
		row.Plays++
		byID[id] = row
		if artist := strings.ToLower(strings.TrimSpace(listen.Artist)); artist != "" {
			artists[artist] = true
		}
	}
	for _, row := range byID {
		report.Recordings = append(report.Recordings, row)
	}
	slices.SortFunc(report.Recordings, func(a, b recordingReportRow) int {
		if order := strings.Compare(a.sortName, b.sortName); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	report.DistinctRecordings, report.DistinctArtists = len(report.Recordings), len(artists)
	fmt.Fprintf(out, "Qualified listens · %d\nDistinct MusicBrainz recordings · %d\nDistinct artists · %d\n", report.QualifiedListens, report.DistinctRecordings, report.DistinctArtists)
	for _, row := range report.Recordings {
		fmt.Fprintf(out, "%s — %s · %d · %s\n", row.Artist, row.Title, row.Plays, row.ID)
	}
	return report, nil
}
