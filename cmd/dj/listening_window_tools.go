package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func listeningWindow(from, to string) (time.Time, time.Time, error) {
	start, e1 := time.ParseInLocation(time.DateOnly, from, time.Local)
	end, e2 := time.ParseInLocation(time.DateOnly, to, time.Local)
	if e1 != nil || e2 != nil || end.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("provide a valid inclusive date range in YYYY-MM-DD format")
	}
	return start, end.AddDate(0, 0, 1), nil
}

func writeListeningRecap(args []string, out io.Writer) error {
	if len(args) != 2 && len(args) != 3 {
		return fmt.Errorf("use dj listening-recap FROM TO [PLAYLIST]")
	}
	start, end, err := listeningWindow(args[0], args[1])
	if err != nil {
		return err
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	entries := history.Derive(sink.ListeningObservations())
	slices.SortStableFunc(entries, func(a, b history.Entry) int { return a.PlayedAt.Compare(b.PlayedAt) })
	seenStations := make(map[string]bool)
	seenTracks := make(map[[2]string]bool)
	seenMedia := make(map[string]bool)
	var media []source.MediaItem
	var discoveries, returns, tracks int
	appendPlayable := func(item source.MediaItem) {
		if item.Ref.Source.Kind != source.KindLocal || seenMedia[progressKey(item)] {
			return
		}
		seenMedia[progressKey(item)] = true
		media = append(media, item)
	}
	fmt.Fprintf(out, "Listening recap · %s through %s\n", args[0], args[1])
	for _, entry := range entries {
		inWindow := !entry.PlayedAt.Before(start) && entry.PlayedAt.Before(end)
		switch entry.Kind {
		case history.KindStation:
			if inWindow {
				if seenStations[entry.StationID] {
					returns++
					fmt.Fprintf(out, "Return · %q\n", entry.StationID)
				} else {
					discoveries++
					fmt.Fprintf(out, "New station · %q\n", entry.StationID)
				}
			}
			seenStations[entry.StationID] = true
		case history.KindTrack:
			key := [2]string{strings.ToLower(entry.Artist), strings.ToLower(entry.Title)}
			if inWindow && !seenTracks[key] {
				tracks++
				fmt.Fprintf(out, "New track · %q — %q\n", entry.Artist, entry.Title)
			}
			seenTracks[key] = true
		case history.KindMedia:
			if inWindow {
				appendPlayable(entry.Media)
			}
		}
	}
	saved := 0
	for _, track := range sink.SavedTracks() {
		if track.SavedAt.Before(start) || !track.SavedAt.Before(end) {
			continue
		}
		saved++
		fmt.Fprintf(out, "Saved · %q — %q\n", track.Artist, track.Title)
		appendPlayable(track.Media)
		for _, alternate := range track.Alternates {
			appendPlayable(alternate)
		}
	}
	fmt.Fprintf(out, "%d new stations · %d return visits · %d new radio tracks · %d saved tracks\n", discoveries, returns, tracks, saved)
	if len(args) == 3 {
		return exportLocalPlaylist(media, args[2], out)
	}
	return nil
}

func reportHistoryDeletionImpact(args []string, in io.Reader, out io.Writer) error {
	if len(args) < 3 || len(args) > 4 || len(args) == 4 && args[3] != "--apply" {
		return fmt.Errorf("use dj history-impact FROM TO all|station|media|track [--apply]")
	}
	from, until, err := listeningWindow(args[0], args[1])
	if err != nil {
		return err
	}
	kind := args[2]
	if kind != "all" && kind != "station" && kind != "media" && kind != "track" {
		return fmt.Errorf("choose all, station, media, or track")
	}
	window := observation.HistoryRange{From: from, Until: until, Stations: kind == "all" || kind == "station", Media: kind == "all" || kind == "media", Tracks: kind == "all" || kind == "track"}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	impact, err := sink.PreviewDeletionImpact(window)
	if err != nil {
		return err
	}
	impactRows := func(label string, before, after int) { fmt.Fprintf(out, "%s · %d → %d\n", label, before, after) }
	fmt.Fprintf(out, "Journal rows selected for deletion · %d\n", impact.Plan.Count)
	impactRows("Confirmed tunes", impact.Before.Tunes, impact.After.Tunes)
	impactRows("Stations with confirmed listens", impact.Before.Stations, impact.After.Stations)
	impactRows("Qualified radio tracks", impact.Before.Tracks, impact.After.Tracks)
	impactRows("Media history entries", impact.Before.Media, impact.After.Media)
	impactRows("Listening time summaries", impact.Before.TimeRows, impact.After.TimeRows)
	impactRows("Saved tracks", impact.Before.Saved, impact.After.Saved)
	fmt.Fprintln(out, "Lyric coverage is stored separately as daily station counts and remains available.")
	if len(args) == 3 || impact.Plan.Count == 0 {
		return nil
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	if err := sink.ApplyDeletion(impact.Plan); err != nil {
		return err
	}
	reopened := observation.OpenUserListeningSink()
	if err := reopened.Err(); err != nil {
		return err
	}
	if reopened.DeletionViewCounts() != impact.After {
		return fmt.Errorf("reopened counts changed after the reviewed deletion")
	}
	_, err = fmt.Fprintln(out, "Verified the reviewed counts after reopening history.")
	return err
}
