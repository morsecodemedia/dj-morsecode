package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func listeningDrilldown(args []string, out io.Writer) error {
	if len(args) != 2 && len(args) != 3 {
		return fmt.Errorf("use listening-drilldown FROM TO [station:ID|source:KIND|session:ID]")
	}
	from, to, err := listeningWindow(args[0], args[1])
	if err != nil {
		return err
	}
	filter, value := "", ""
	if len(args) == 3 {
		filter, value, _ = strings.Cut(args[2], ":")
		if value == "" || (filter != "station" && filter != "session" && filter != "source") {
			return fmt.Errorf("choose station, session, or source")
		}
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	stations, media, tracks := sink.ListeningObservations()
	type tally struct {
		name, artist  string
		count, copies int
	}
	rows := make(map[string]tally)
	var airings historicalAirings
	showCounts := make(map[historicalAiring]int)
	countShow := func(station string, at time.Time) {
		if airings == nil {
			airings = loadHistoricalAirings(from, to, time.Now())
		}
		if show, ok := airings.match(station, at); ok {
			showCounts[show]++
		}
	}
	recordingCopies := make(map[string]int)
	for _, cached := range loadLocalIndex(localIndexPath()) {
		item := cached.Item
		if item.RecordingID != "" {
			recordingCopies[item.RecordingID]++
		}
	}
	inside := func(at time.Time) bool { return !at.Before(from) && at.Before(to) }
	for _, track := range tracks {
		if !inside(track.PlayedAt) || filter == "station" && track.StationID != value || filter == "session" && track.SessionID != value || filter == "source" && value != "radio" {
			continue
		}
		key := track.StationID + "\x00" + track.RecordingID
		if track.RecordingID == "" {
			key += "\x00" + strings.ToLower(track.Artist) + "\x00" + strings.ToLower(track.Title)
		}
		row := rows[key]
		row.name, row.artist = track.Title, track.Artist
		row.copies = recordingCopies[track.RecordingID]
		row.count++
		rows[key] = row
		countShow(track.StationID, track.PlayedAt)
	}
	for _, event := range stations {
		if event.Kind != observation.StationTuneConfirmed || !inside(event.ObservedAt) ||
			filter == "station" && event.StationID != value || filter == "session" && event.SessionID != value ||
			filter == "source" && value != "radio" {
			continue
		}
		key := event.StationID + "\x00tunes"
		row := rows[key]
		row.name = "Confirmed tunes"
		row.count++
		rows[key] = row
		countShow(event.StationID, event.ObservedAt)
	}
	for _, event := range media {
		if !inside(event.ObservedAt) || filter == "station" || filter == "session" && event.SessionID != value || filter == "source" && string(event.Item.Ref.Source.Kind) != value {
			continue
		}
		key := "media\x00" + progressKey(event.Item)
		row := rows[key]
		row.name, row.artist = event.Item.Title, event.Item.Artist
		row.count++
		rows[key] = row
	}
	keys := slices.Sorted(maps.Keys(rows))
	slices.SortStableFunc(keys, func(a, b string) int { return rows[b].count - rows[a].count })
	for _, key := range keys[:min(200, len(keys))] {
		row := rows[key]
		scope, _, _ := strings.Cut(key, "\x00")
		fmt.Fprintf(out, "%d · %q · %q / %q", row.count, scope, row.artist, row.name)
		if row.copies > 0 {
			fmt.Fprintf(out, " · %d indexed copies with matching recording ID", row.copies)
		}
		fmt.Fprintln(out)
	}
	if len(keys) > 200 {
		fmt.Fprintf(out, "Showing 200 of %d groups.\n", len(keys))
	}
	for _, show := range slices.SortedFunc(maps.Keys(showCounts), compareHistoricalAirings) {
		fmt.Fprintf(out, "%d radio observations · %q · %q · %s · publisher schedule\n",
			showCounts[show], show.station, show.title, show.start.Format(time.RFC3339))
	}
	return nil
}
