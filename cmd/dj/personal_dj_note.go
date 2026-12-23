package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type personalDJNoteEditor struct {
	Step, ID, Path    string
	Text, URL, Status string
}

func personalDJNotePath(id string) (string, error) {
	if !recordingIDPattern.MatchString(id) {
		return "", fmt.Errorf("a confirmed recording is required")
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "personal-dj-notes", strings.ToLower(id)+".json"), err
}

func loadPersonalDJNote(id string) (metadata.TrackNote, error) {
	path, err := personalDJNotePath(id)
	if err != nil {
		return metadata.TrackNote{}, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return metadata.TrackNote{}, nil
	}
	if err != nil {
		return metadata.TrackNote{}, err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 8<<10)
	if err != nil {
		return metadata.TrackNote{}, err
	}
	var note metadata.TrackNote
	if err := json.Unmarshal(data, &note); err != nil {
		return metadata.TrackNote{}, err
	}
	note.Text = cleanStationName(note.Text)
	source, err := remote.URL(note.URL, nil)
	if err != nil || !validPersonalNoteText(note.Text) {
		return metadata.TrackNote{}, fmt.Errorf("invalid personal DJ Note for %s", id)
	}
	note.Source, note.URL = "Personal DJ Note · "+source.Hostname(), source.String()
	return note, nil
}

func validPersonalNoteText(text string) bool {
	return text != "" && len([]rune(text)) <= 240
}

func (m model) openPersonalDJNote() model {
	if m.EnrichmentStatus != metadata.MatchAccepted {
		return m
	}
	id := musicBrainzRecordingID(m.EnrichmentMatch.Track)
	path, err := personalDJNotePath(id)
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	note, err := loadPersonalDJNote(id)
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	m.PersonalNoteEditor = personalDJNoteEditor{Step: "text", ID: id, Path: path, Text: note.Text, URL: note.URL}
	return m
}

func (m model) updatePersonalDJNote(key tea.KeyMsg) model {
	v := &m.PersonalNoteEditor
	if v.ID != musicBrainzRecordingID(m.EnrichmentMatch.Track) || m.EnrichmentStatus != metadata.MatchAccepted {
		*v = personalDJNoteEditor{}
		return m
	}
	if key.String() == "esc" {
		if v.Step == "review" {
			v.Step = "url"
		} else if v.Step == "url" {
			v.Step = "text"
		} else {
			*v = personalDJNoteEditor{}
		}
		return m
	}
	switch v.Step {
	case "text":
		if key.String() == "enter" {
			v.Text = cleanStationName(v.Text)
			if validPersonalNoteText(v.Text) {
				v.Step, v.Status = "url", ""
			} else {
				v.Status = "Enter a story between 1 and 240 characters."
			}
		} else {
			v.Text = editLine(v.Text, key)
		}
	case "url":
		if key.String() == "enter" {
			link, err := remote.URL(v.URL, nil)
			if err != nil {
				v.Status = "Enter an HTTP or HTTPS source URL."
			} else {
				v.URL, v.Step, v.Status = link.String(), "review", ""
			}
		} else {
			v.URL = editLine(v.URL, key)
		}
	case "review":
		if key.String() == "s" {
			link, _ := remote.URL(v.URL, nil)
			note := metadata.TrackNote{Text: v.Text, Source: "Personal DJ Note · " + link.Hostname(), URL: v.URL}
			if err := saveStateJSON(v.Path, note); err != nil {
				v.Status = err.Error()
				return m
			}
			m.PersonalTrackNote = note
			*v = personalDJNoteEditor{}
			m.showTrackNote(note.Text, time.Now())
		}
	}
	return m
}

func (m model) renderPersonalDJNote() string {
	v := m.PersonalNoteEditor
	rows := []string{m.EnrichmentMatch.Track.Artist + " — " + m.EnrichmentMatch.Track.Title}
	footer := "enter continue • esc back"
	switch v.Step {
	case "text":
		rows = append(rows, "Story  "+v.Text+"▏")
	case "url":
		rows = append(rows, "Source URL  "+v.URL+"▏")
	case "review":
		rows = append(rows, v.Text, v.URL, "MusicBrainz recording "+v.ID)
		footer = "s save • esc edit"
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("PERSONAL DJ NOTE", rows, m.Width, footer)
}
