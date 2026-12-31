package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"path/filepath"
	"slices"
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
			end := transcript.CueEnd(i, duration)
			if cue.Untimed || cue.Start < 0 || end.Milliseconds() <= cue.Start.Milliseconds() {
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
	return reviewOfflineTranscript(selector, nil, out, false)
}

func reviewOfflineTranscript(selector string, in io.Reader, out io.Writer, review bool) error {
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
	return applyReviewedTranscript(item, path, prior, transcript, version, in, out, review)
}

func applyReviewedTranscript(item source.MediaItem, path string, prior offlineEpisodeMetadata, transcript podcast.Transcript, version int, in io.Reader, out io.Writer, review bool) error {

	var confirm func() (bool, error)
	if in != nil {
		scanner := bufio.NewScanner(in)
		confirm = func() (bool, error) {
			fmt.Fprintln(out, "Type yes to apply or press Enter to skip.")
			if !scanner.Scan() {
				return false, scanner.Err()
			}
			return strings.EqualFold(strings.TrimSpace(scanner.Text()), "yes"), nil
		}
	}
	changes := savedTranscriptCueChanges(item, prior.Transcript, transcript)
	if review {
		reportTranscriptComparison(out, prior.Transcript, transcript)
		for _, change := range changes {
			if change.Removed {
				fmt.Fprintf(out, "%q at %s · cue removed or ambiguous\n", ui.PlainLine(change.Name), change.Old)
				continue
			}
			fmt.Fprintf(out, "%q · matching cue moved to %s\n", ui.PlainLine(change.Name), change.New)
		}
		if in == nil {
			return nil
		}
		fmt.Fprintln(out, "Apply the refreshed transcript?")
		ok, err := confirm()
		if err != nil || !ok {
			return err
		}
	}
	if err := storeRefreshedTranscript(item, path, prior, transcript, version); err != nil {
		return err
	}
	fmt.Fprintf(out, "Refreshed %d publisher cues for %s.\n", len(transcript.Cues), ui.PlainLine(item.Title))
	for _, change := range changes {
		if !review {
			fmt.Fprintf(out, "%q at %s needs review.\n", ui.PlainLine(change.Name), change.Old)
			continue
		}
		if !change.Removed && change.Retime {
			fmt.Fprintf(out, "Retime %q from %s to %s?\n", ui.PlainLine(change.Name), change.Old, change.New)
			ok, err := confirm()
			if err != nil {
				return err
			}
			if ok {
				if err := retimeTranscriptBookmark(item, change); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func reportTranscriptComparison(out io.Writer, before, after podcast.Transcript) {
	type cueTimes struct {
		at    time.Duration
		timed bool
	}
	index := func(t podcast.Transcript) map[string][]cueTimes {
		result := make(map[string][]cueTimes)
		for _, cue := range t.Cues {
			key := transcriptCueIdentity(cue)
			result[key] = append(result[key], cueTimes{cue.Start, t.Timed && !cue.Untimed})
		}
		return result
	}
	old, next := index(before), index(after)
	added, removed, shifted := 0, 0, 0
	for k, values := range old {
		matches := next[k]
		removed += max(0, len(values)-len(matches))
		if len(values) == 1 && len(matches) == 1 && values[0] != matches[0] {
			shifted++
		}
	}
	for k, values := range next {
		added += max(0, len(values)-len(old[k]))
	}
	fmt.Fprintf(out, "Publisher cues · %d added · %d removed · %d changed timing\n", added, removed, shifted)
}

func retimeTranscriptBookmark(item source.MediaItem, change transcriptCueChange) error {
	dir, err := mediaBookmarksDir(item)
	if err != nil {
		return err
	}
	file := filepath.Join(dir, change.Bookmark.File)
	return withStateLock(file, func() error {
		bookmarks, err := readMediaBookmarks(dir)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(bookmarks, func(mark mediaBookmark) bool { return mark.File == change.Bookmark.File })
		if i < 0 {
			return errStateChanged
		}
		mark := bookmarks[i]
		if mark.Name != change.Bookmark.Name || mark.Position != change.Bookmark.Position || mark.End != change.Bookmark.End || progressKey(mark.Item) != progressKey(change.Bookmark.Item) {
			return errStateChanged
		}
		if mark.End > 0 {
			mark.End += change.New - mark.Position
			if item.Duration > 0 && mark.End > item.Duration {
				return fmt.Errorf("retimed range falls beyond episode duration")
			}
		}
		mark.Position = change.New
		return saveStateJSON(file, mark)
	})
}

func searchOfflineTranscripts(args []string, out io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("use dj transcript-search [show:NAME] [speaker:NAME] PHRASE")
	}
	items, err := downloadedEpisodes()
	if err != nil {
		return err
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return err
	}
	seenItems := make(map[string]bool)
	for _, item := range items {
		seenItems[progressKey(item)] = true
	}
	for _, feed := range feeds {
		for _, item := range feed.Episodes {
			key := progressKey(item)
			if !seenItems[key] && (len(readLocalTranscript(item).Cues) > 0 || len(cachedTranscript(item).Data.Cues) > 0) {
				items = append(items, item)
				seenItems[key] = true
			}
		}
	}
	slices.SortStableFunc(items, func(a, b source.MediaItem) int { return strings.Compare(a.Title, b.Title) })
	count := 0
	for _, item := range items {
		type hit struct {
			cue   podcast.Cue
			timed bool
			label string
		}
		var hits []hit
		metadata := readOfflineEpisodeMetadata(item)
		publisher, _ := reviewedTranscript(item, metadata.Transcript, metadata.TranscriptEnclosure)
		if len(publisher.Cues) == 0 {
			cached := cachedTranscript(item)
			publisher, _ = reviewedTranscript(item, cached.Data, cached.Enclosure)
		}
		for _, edition := range []struct {
			label string
			data  podcast.Transcript
		}{
			{"publisher", publisher}, {"local", readLocalTranscript(item)},
		} {
			for _, cue := range edition.data.Cues {
				if !matchesOfflineTranscriptTerms(args, item, cue) {
					continue
				}
				timed := edition.data.Timed && !cue.Untimed
				match := slices.IndexFunc(hits, func(other hit) bool {
					return other.label != edition.label &&
						transcriptCueText(other.cue) == transcriptCueText(cue) && other.timed == timed &&
						(!timed || (other.cue.Start-cue.Start).Abs() <= 250*time.Millisecond && (other.cue.End-cue.End).Abs() <= 250*time.Millisecond)
				})
				if match >= 0 {
					hits[match].label = "publisher + local"
					continue
				}
				hits = append(hits, hit{cue, timed, edition.label})
			}
		}
		for _, hit := range hits {
			cue := hit.cue
			at := "untimed"
			if hit.timed {
				at = cue.Start.String()
			}
			body := []rune(ui.PlainLine(cue.Text))
			if len(body) > 200 {
				body = append(body[:200], '…')
			}
			if _, err := fmt.Fprintf(out, "%s · %s — %s · %s · %s · %s\n  %s\n", mediaBookmarkItemKey(item), ui.PlainLine(item.Artist), ui.PlainLine(item.Title), hit.label, at, ui.PlainLine(cue.Speaker), string(body)); err != nil {
				return err
			}
			count++
			if count == 50 {
				_, err = fmt.Fprintln(out, "Showing the first 50 matches.")
				return err
			}
		}
	}

	if count == 0 {
		_, err = fmt.Fprintln(out, "No matches in saved transcripts.")
	}
	return err
}

func matchesOfflineTranscriptTerms(args []string, item source.MediaItem, cue podcast.Cue) bool {
	var phrase []string
	for _, arg := range args {
		field, value, found := strings.Cut(arg, ":")
		if found {
			switch strings.ToLower(field) {
			case "show":
				if strings.TrimSpace(value) == "" || !matchesDiscovery(value, item.Album, item.Artist) {
					return false
				}
				continue
			case "speaker":
				if strings.TrimSpace(value) == "" || !matchesDiscovery(value, cue.Speaker) {
					return false
				}
				continue
			}
		}
		phrase = append(phrase, arg)
	}
	return len(phrase) == 0 || strings.Contains(strings.ToLower(strings.Join(strings.Fields(cue.Text), " ")), strings.ToLower(strings.Join(strings.Fields(strings.Join(phrase, " ")), " ")))
}
