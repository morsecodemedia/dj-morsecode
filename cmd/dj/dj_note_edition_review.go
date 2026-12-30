package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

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
		return recordDJEdition(path, current, draft)
	})
}

type djEditionRevision struct {
	At      time.Time
	Edition reviewedDJEdition
}

func recordDJEdition(path string, current []byte, next reviewedDJEdition) error {
	before := reviewedDJEdition{}
	if len(current) > 0 && json.Unmarshal(current, &before) != nil {
		return fmt.Errorf("saved edition is unreadable")
	}
	if reflect.DeepEqual(before, next) {
		return nil
	}
	revisions, err := readOptionalJSON[[]djEditionRevision](path + ".history")
	if err != nil {
		return err
	}
	if before.Name != "" {
		revisions = append(revisions, djEditionRevision{time.Now().UTC(), before})
	}
	if err := saveStateJSON(path+".history", revisions[max(0, len(revisions)-20):]); err != nil {
		return err
	}
	return saveStateJSON(path, next)
}

func reviewDJEditionRevision(args []string, in io.Reader, out io.Writer) error {
	if len(args) > 2 || len(args) == 2 && args[1] != "--restore" {
		return fmt.Errorf("use dj dj-note-edition-history [REVISION [--restore]]")
	}
	path, err := appConfigPath(reviewedEditionFile)
	if err != nil {
		return err
	}
	revisions, err := readOptionalJSON[[]djEditionRevision](path + ".history")
	if err != nil {
		return err
	}
	if len(args) == 0 {
		for i := len(revisions) - 1; i >= 0; i-- {
			fmt.Fprintf(out, "%d · %s · %q · %d recordings\n", len(revisions)-i, revisions[i].At.Format(time.RFC3339), revisions[i].Edition.Name, len(revisions[i].Edition.Recordings))
		}
		return nil
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 || n > len(revisions) {
		return fmt.Errorf("choose a listed edition revision")
	}
	next := revisions[len(revisions)-n].Edition
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var before reviewedDJEdition
	if err := json.Unmarshal(current, &before); err != nil {
		return err
	}
	for id, notes := range before.Recordings {
		for _, note := range notes {
			if !slices.Contains(next.Recordings[id], note) {
				fmt.Fprintf(out, "Remove %s · %q · %q\n", id, note.Text, note.URL)
			}
		}
	}
	for id, notes := range next.Recordings {
		for _, note := range notes {
			if !slices.Contains(before.Recordings[id], note) {
				fmt.Fprintf(out, "Restore %s · %q · %q\n", id, note.Text, note.URL)
			}
		}
	}
	if len(args) == 1 {
		return nil
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(current) != string(latest) {
			return errStateChanged
		}
		return recordDJEdition(path, latest, next)
	})
}
