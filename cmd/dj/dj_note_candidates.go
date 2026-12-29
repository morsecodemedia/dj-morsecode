package main

import (
	"cmp"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

var recordingIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type djNoteCandidate struct {
	Artist, Title, RecordingID string
	Plays                      int
	Last                       time.Time
}

func djNoteCandidates(listens []observation.RadioTrackListen) []djNoteCandidate {
	groups := make(map[string]djNoteCandidate)
	for _, listen := range listens {
		artist, title := cleanStationName(listen.Artist), cleanStationName(listen.Title)
		if artist == "" || title == "" {
			continue
		}
		id := strings.ToLower(listen.RecordingID)
		key := id
		if !recordingIDPattern.MatchString(id) {
			id = ""
			key = strings.ToLower(artist + "\x00" + title)
		}
		candidate := groups[key]
		candidate.Plays++
		if candidate.Last.IsZero() || listen.PlayedAt.After(candidate.Last) {
			candidate.Last = listen.PlayedAt
			candidate.Artist, candidate.Title, candidate.RecordingID = artist, title, id
		}
		groups[key] = candidate
	}
	var shortlist []djNoteCandidate
	for _, candidate := range groups {
		if candidate.Plays >= 2 {
			shortlist = append(shortlist, candidate)
		}
	}
	slices.SortFunc(shortlist, func(a, b djNoteCandidate) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), b.Last.Compare(a.Last), cmp.Compare(a.Artist, b.Artist),
			cmp.Compare(a.Title, b.Title), cmp.Compare(a.RecordingID, b.RecordingID))
	})
	return shortlist
}

func reportDJNoteCandidates(out io.Writer, research ...bool) error {
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	candidates := djNoteCandidates(sink.RadioListens())
	if len(candidates) == 0 {
		_, err := fmt.Fprintln(out, "No repeated qualified recordings found.")
		return err
	}
	if len(research) > 0 && research[0] {
		return writeDJNoteResearch(candidates, out)
	}
	for _, candidate := range candidates {
		search := url.Values{"query": {candidate.Artist + " " + candidate.Title}, "type": {"recording"}}
		recording := "Needs recording match · https://musicbrainz.org/search?" + search.Encode()
		if candidate.RecordingID != "" {
			recording = "https://musicbrainz.org/recording/" + candidate.RecordingID
		}
		status := "Needs a published source"
		if notes := loadReviewedNotes(candidate.RecordingID); len(notes) > 0 {
			status = fmt.Sprintf("%d reviewed facts · %s", len(notes), notes[0].URL)
		} else if note, ok := djStories[candidate.RecordingID]; ok {
			status = fmt.Sprintf("%d curated facts · %s", 1+len(additionalDJStories[candidate.RecordingID]), note.URL)
		}
		if _, err := fmt.Fprintf(out, "%d plays · %s — %s · last %s\n  %s\n  %s\n", candidate.Plays, candidate.Artist, candidate.Title, candidate.Last.Local().Format(time.DateOnly), recording, status); err != nil {
			return err
		}
	}
	return nil
}

func writeDJNoteResearch(candidates []djNoteCandidate, out io.Writer) error {
	type row struct {
		djNoteCandidate
		cited, duplicates, missing int
	}
	var rows []row
	for _, candidate := range candidates {
		if candidate.RecordingID == "" {
			continue
		}
		var notes []metadata.TrackNote
		if lead, ok := djStories[candidate.RecordingID]; ok {
			notes = append(notes, lead)
		}
		notes = append(notes, additionalDJStories[candidate.RecordingID]...)
		notes = append(notes, loadReviewedNotes(candidate.RecordingID)...)
		r := row{djNoteCandidate: candidate}
		seen, cited := make(map[string]bool), make(map[string]bool)
		for _, note := range notes {
			key := strings.ToLower(strings.Join(strings.Fields(note.Text), " "))
			if seen[key] {
				r.duplicates++
			}
			seen[key] = true
			u, err := url.Parse(note.URL)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.TrimSpace(note.Source) == "" || key == "" {
				r.missing++
				continue
			}
			cited[key] = true
		}
		r.cited = len(cited)
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "No repeated confirmed recordings to prioritize.")
		return err
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(b.Plays*(a.cited+1), a.Plays*(b.cited+1)), cmp.Compare(b.Plays, a.Plays))
	})
	for _, r := range rows {
		if _, err := fmt.Fprintf(out, "%s — %s · %d plays · %d distinct cited facts · %d duplicate entries · %d missing citations\n  https://musicbrainz.org/recording/%s\n", r.Artist, r.Title, r.Plays, r.cited, r.duplicates, r.missing, r.RecordingID); err != nil {
			return err
		}
	}
	return nil
}
