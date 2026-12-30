package main

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

func reviewedNotesPath(id string) (string, error) {
	if !recordingIDPattern.MatchString(id) {
		return "", fmt.Errorf("choose a confirmed MusicBrainz recording ID")
	}
	return appConfigPath("reviewed-notes/" + strings.ToLower(id) + ".json")
}

func loadReviewedNotes(id string) []metadata.TrackNote {
	path, err := reviewedNotesPath(id)
	if err != nil {
		return nil
	}
	notes, _ := readOptionalJSON[[]metadata.TrackNote](path)
	notes = append(notes, reviewedEditionNotes(strings.ToLower(id))...)
	return notes[:min(maxTrackPopups, len(notes))]
}

func reviewDJNote(id string, input io.Reader, out io.Writer) error {
	id = strings.ToLower(id)
	path, err := reviewedNotesPath(id)
	if err != nil {
		return err
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	candidates := djNoteCandidates(sink.RadioListens())
	index := slices.IndexFunc(candidates, func(c djNoteCandidate) bool { return c.RecordingID == id })
	if index < 0 {
		return fmt.Errorf("choose an exact recording ID from dj dj-note-candidates")
	}
	match := candidates[index]
	fmt.Fprintf(out, "Review %s — %s · https://musicbrainz.org/recording/%s\n", match.Artist, match.Title, id)
	old, err := readOptionalJSON[[]metadata.TrackNote](path)
	if err != nil {
		return err
	}
	for _, note := range old {
		fmt.Fprintf(out, "Saved · %s · %s\n", note.Text, note.Source)
	}
	if len(old) >= maxTrackPopups {
		return fmt.Errorf("this recording already has %d reviewed notes", maxTrackPopups)
	}
	scanner := bufio.NewScanner(input)
	read := func(label string) string {
		fmt.Fprintln(out, label)
		if scanner.Scan() {
			return cleanStationName(scanner.Text())
		}
		return ""
	}
	note := metadata.TrackNote{Text: read("Write a short fact about this recording"), Source: read("Source name"), URL: read("Published source URL")}
	url, err := remote.URL(note.URL, nil)
	if err != nil || url.Scheme != "https" || note.Source == "" || len([]rune(note.Source)) > 80 || note.Text == "" || len([]rune(note.Text)) > 190 {
		return fmt.Errorf("provide a fact up to 190 characters, source name, and HTTPS citation")
	}
	if slices.ContainsFunc(old, func(existing metadata.TrackNote) bool { return existing.Text == note.Text }) {
		return fmt.Errorf("this fact is already saved")
	}
	fmt.Fprintf(out, "Popup preview · %s · %s\n", note.Text, note.Source)
	fmt.Fprintln(out, note.URL)
	if answer := read("Save this note for the displayed recording? [yes/no]"); !strings.EqualFold(answer, "yes") {
		return scanner.Err()
	}
	return saveReviewedPreference(path, func() ([]metadata.TrackNote, error) { return readOptionalJSON[[]metadata.TrackNote](path) }, old, append(slices.Clone(old), note))
}
