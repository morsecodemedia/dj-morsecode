package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const reviewedEditionFile = "reviewed-dj-edition.json"

type reviewedDJEdition struct {
	Name       string
	Recordings map[string][]metadata.TrackNote
}

func reviewedEditionNotes(id string) []metadata.TrackNote {
	path, err := appConfigPath(reviewedEditionFile)
	if err != nil {
		return nil
	}
	edition, _ := readOptionalJSON[reviewedDJEdition](path)
	return edition.Recordings[id]
}

func reviewDJEdition(file string, in io.Reader, out io.Writer) error {
	draft, err := readOfflineAuditFile[reviewedDJEdition](file, 256<<10)
	if err != nil {
		return err
	}
	draft.Name = cleanStationName(draft.Name)
	if !validQueueName(draft.Name) || len(draft.Recordings) < 1 || len(draft.Recordings) > 20 {
		return fmt.Errorf("provide a name and facts for 1–20 recordings")
	}
	known := make(map[string]bool)
	for id := range djStories {
		known[id] = true
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	for _, listen := range sink.RadioListens() {
		known[strings.ToLower(listen.RecordingID)] = true
	}
	seen := make(map[string]bool)
	fmt.Fprintf(out, "Review edition %q\n", draft.Name)
	for id, notes := range draft.Recordings {
		if !recordingIDPattern.MatchString(id) || !known[id] || len(notes) < 2 || len(notes) > maxTrackPopups {
			return fmt.Errorf("each recording needs a confirmed ID and 2–%d facts", maxTrackPopups)
		}
		for _, note := range notes {
			text := strings.ToLower(strings.Join(strings.Fields(note.Text), " "))
			u, err := remote.URL(note.URL, nil)
			if text == "" || len([]rune(note.Text)) > 190 || strings.TrimSpace(note.Source) == "" || err != nil || u.Scheme != "https" || seen[text] {
				return fmt.Errorf("edition contains duplicate text, missing citations or invalid fact length")
			}
			seen[text] = true
			fmt.Fprintf(out, "%s · %q · %q · %q\n", id, note.Text, note.Source, note.URL)
		}
	}
	path, err := appConfigPath(reviewedEditionFile)
	if err != nil {
		return err
	}
	before, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		current, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if string(current) != string(before) {
			return errStateChanged
		}
		return saveStateJSON(path, draft)
	})
}
