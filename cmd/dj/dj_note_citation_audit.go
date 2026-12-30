package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

func auditDJNoteCitations(id string, out io.Writer) error {
	id = strings.ToLower(id)
	if !recordingIDPattern.MatchString(id) {
		return fmt.Errorf("choose a confirmed MusicBrainz recording ID")
	}
	notes := slices.Clone(loadReviewedNotes(id))
	if personal, err := loadPersonalDJNote(id); err == nil && personal.Text != "" {
		notes = append(notes, personal)
	}
	if first, found := djStories[id]; found {
		notes = append(notes, first)
		notes = append(notes, additionalDJStories[id]...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	client := remote.Client(4*time.Second, "")
	defer client.CloseIdleConnections()
	return checkDJNoteCitations(ctx, client, notes, out)
}

func checkDJNoteCitations(ctx context.Context, client *http.Client, notes []metadata.TrackNote, out io.Writer) error {
	checked := map[string]string{}
	for i, note := range notes {
		u, err := remote.URL(note.URL, nil)
		if err != nil || u.Scheme != "https" || u.User != nil {
			fmt.Fprintf(out, "Fact %d · %q · review citation\n", i+1, note.Source)
			continue
		}
		// Omit query and fragment data even for reviewed personal sources.
		u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
		key := u.String()
		status, found := checked[key]
		if !found {
			status = checkDJNoteCitation(ctx, client, key)
			checked[key] = status
		}
		fmt.Fprintf(out, "Fact %d · %q · %s · %s\n", i+1, note.Source, u.Hostname(), status)
	}
	if len(notes) == 0 {
		fmt.Fprintln(out, "No local citations for this recording.")
	}
	return nil
}

func checkDJNoteCitation(ctx context.Context, client *http.Client, address string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil {
		return "review citation"
	}
	resp, err := client.Do(req)
	if err != nil {
		return "reachability unknown"
	}
	_ = resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound:
		return "missing · review claim"
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return "reachability unconfirmed"
	case resp.Request == nil || resp.Request.URL.String() != address:
		return "redirected · review source"
	default:
		return "reachable"
	}
}
