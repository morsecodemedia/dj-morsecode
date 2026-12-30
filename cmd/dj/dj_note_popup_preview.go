package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

func previewDJNotePopups(args []string, out io.Writer) error {
	if len(args) < 2 || len(args) > 3 || !recordingIDPattern.MatchString(args[0]) {
		return fmt.Errorf("use dj dj-note-popup-preview RECORDING_ID LENGTH_SECONDS [SEED]")
	}
	id := strings.ToLower(args[0])
	seconds, err := strconv.Atoi(args[1])
	if err != nil || seconds < 1 || seconds > 3600 {
		return fmt.Errorf("choose a preview length between 1 and 3600 seconds")
	}
	var seed uint64 = 1
	if len(args) == 3 {
		seed, err = strconv.ParseUint(args[2], 10, 64)
		if err != nil {
			return fmt.Errorf("choose a nonnegative integer seed")
		}
	}
	notes := slices.Clone(loadReviewedNotes(id))
	if personal, err := loadPersonalDJNote(id); err == nil && personal.Text != "" {
		notes = append(notes, personal)
	}
	if first, found := djStories[id]; found {
		notes = append(notes, first)
		notes = append(notes, additionalDJStories[id]...)
	}
	path, err := appConfigPath(djNoteRecencyFile)
	if err != nil {
		return err
	}
	return writeDJNotePopupPreview(notes, loadDJNoteRecency(path), id, time.Duration(seconds)*time.Second, seed, out)
}

func writeDJNotePopupPreview(notes []metadata.TrackNote, recency []djNoteRecency, recording string, duration time.Duration, seed uint64, out io.Writer) error {
	random := rand.New(rand.NewPCG(seed, 0))
	seen := make(map[string]bool)
	var eligible []metadata.TrackNote
	for _, note := range notes {
		text := strings.ToLower(strings.Join(strings.Fields(note.Text), " "))
		switch {
		case text == "" || note.Source == "":
			fmt.Fprintln(out, "Review: a fact is missing its text or source.")
		case seen[text]:
			fmt.Fprintf(out, "Review: repeated fact %q.\n", note.Text)
		default:
			if len([]rune(note.Text)) > 190 {
				fmt.Fprintf(out, "Review: fact is longer than 190 characters: %q.\n", note.Text)
			}
			seen[text] = true
			if len(eligible) < 12 {
				eligible = append(eligible, note)
			}
		}
	}
	at := time.Duration(12+random.IntN(17)) * time.Second
	shown := 0
	for len(eligible) > 0 && shown < maxTrackPopups && duration-at >= djNoteDuration {
		i := selectDJNoteByRecency(eligible, recording, recency, random.IntN)
		note := eligible[i]
		fmt.Fprintf(out, "%s · %q · %q\n", at, note.Text, note.Source)
		eligible = slices.Delete(eligible, i, i+1)
		shown++
		at += time.Duration(22+random.IntN(18)) * time.Second
	}
	_, err := fmt.Fprintf(out, "Previewed %d popup(s) in %s using locally available notes.\n", shown, duration)
	return err
}
