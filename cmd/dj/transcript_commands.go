package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func listOfflineTranscripts(out io.Writer) error {
	items, err := downloadedEpisodes()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "No downloaded episodes.")
	}
	for _, item := range items {
		transcript := readOfflineEpisodeMetadata(item).Transcript
		fmt.Fprintf(out, "%s · %s — %s · %d cues\n",
			mediaBookmarkItemKey(item), ui.PlainLine(item.Artist), ui.PlainLine(item.Title), len(transcript.Cues))
	}
	return nil
}

func findTranscriptEpisode(selector string) (source.MediaItem, error) {
	items, err := downloadedEpisodes()
	if err != nil {
		return source.MediaItem{}, err
	}
	var result source.MediaItem
	for _, item := range items {
		if selector != mediaBookmarkItemKey(item) && !strings.EqualFold(strings.TrimSpace(selector), item.Title) {
			continue
		}
		if result.Valid() {
			return source.MediaItem{}, fmt.Errorf("multiple downloaded episodes match %q; select the ID from dj transcript-list", selector)
		}
		result = item
	}
	if !result.Valid() {
		return source.MediaItem{}, fmt.Errorf("no downloaded episode matches %q; see dj transcript-list", selector)
	}
	return result, nil
}

func exportOfflineTranscript(selector, destination string, out io.Writer) error {
	extension := strings.ToLower(filepath.Ext(destination))
	switch extension {
	case ".txt", ".vtt", ".json":
	default:
		return fmt.Errorf("choose a .txt, .vtt, or .json output file")
	}
	item, err := findTranscriptEpisode(selector)
	if err != nil {
		return err
	}
	transcript := readOfflineEpisodeMetadata(item).Transcript
	if len(transcript.Cues) == 0 {
		return fmt.Errorf("no cached publisher transcript for this episode; use dj transcript-refresh")
	}
	file, err := stateFile(destination)
	if err != nil {
		return err
	}
	skipped, err := writeTranscriptExport(file, extension, transcript, item.Duration)
	if err := finishStateExport(file, err); err != nil {
		return err
	}
	if skipped > 0 {
		fmt.Fprintf(out, "%d cues omitted because their start or end could not be determined. JSON and plain text retain them.\n", skipped)
	}
	return nil
}

func writeTranscriptExport(out io.Writer, extension string, transcript podcast.Transcript, duration time.Duration) (int, error) {
	switch extension {
	case ".json":
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return 0, encoder.Encode(transcript)
	case ".txt":
		for _, cue := range transcript.Cues {
			line := strings.TrimSpace(cue.Text)
			if speaker := strings.TrimSpace(cue.Speaker); speaker != "" {
				line = speaker + ": " + line
			}
			if _, err := fmt.Fprintln(out, line); err != nil {
				return 0, err
			}
		}
		return 0, nil
	case ".vtt":
		if !transcript.Timed {
			return 0, fmt.Errorf("this transcript has no timecodes; export .txt or .json")
		}
		if _, err := io.WriteString(out, "WEBVTT\n\n"); err != nil {
			return 0, err
		}
		skipped := 0
		for i, cue := range transcript.Cues {
			end := cue.End
			if end <= cue.Start {
				end = duration
				if i+1 < len(transcript.Cues) {
					end = transcript.Cues[i+1].Start
				}
			}
			if cue.Start < 0 || end.Milliseconds() <= cue.Start.Milliseconds() {
				skipped++
				continue
			}
			text := html.EscapeString(strings.Join(strings.Fields(cue.Text), " "))
			if speaker := strings.Join(strings.Fields(cue.Speaker), " "); speaker != "" {
				text = "<v " + html.EscapeString(speaker) + ">" + text + "</v>"
			}
			if _, err := fmt.Fprintf(out, "%s --> %s\n%s\n\n", vttTimestamp(cue.Start), vttTimestamp(end), text); err != nil {
				return skipped, err
			}
		}
		if skipped == len(transcript.Cues) {
			return skipped, fmt.Errorf("no complete cue ranges; export .txt or .json")
		}
		return skipped, nil
	default:
		return 0, fmt.Errorf("unsupported transcript output format")
	}
}

func vttTimestamp(at time.Duration) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", at/time.Hour, at/time.Minute%60, at/time.Second%60, at/time.Millisecond%1000)
}

func refreshOfflineTranscript(selector string, out io.Writer) error {
	item, err := findTranscriptEpisode(selector)
	if err != nil {
		return err
	}
	path, _ := localPodcastEpisode(item)
	if path == "" {
		return fmt.Errorf("episode download is unavailable")
	}
	prior := readOfflineEpisodeMetadata(item)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	transcript, version, err := podcast.ReadTranscriptVersion(ctx, item, 0)
	if err != nil {
		return fmt.Errorf("refresh publisher transcript: %s", safeDiagnostic(err.Error()))
	}
	changes := savedTranscriptCueChanges(item, prior.Transcript, transcript)
	if err := storeRefreshedTranscript(item, path, prior, transcript, version); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Refreshed %d publisher cues for %s.\n", len(transcript.Cues), ui.PlainLine(item.Title))
	if err == nil && len(changes) > 0 {
		_, err = fmt.Fprintln(out, "Saved transcript cue bookmarks need review; bookmark times were left unchanged.")
		for _, change := range changes {
			if err != nil {
				break
			}
			if change.Removed {
				_, err = fmt.Fprintf(out, "Removed cue: %s at %s.\n", change.Name, change.Old)
			} else {
				_, err = fmt.Fprintf(out, "Moved cue: %s from %s to %s.\n", change.Name, change.Old, change.New)
			}
		}
	}
	return err
}
