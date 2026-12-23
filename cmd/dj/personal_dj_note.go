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
	"github.com/charmbracelet/x/ansi"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type personalDJNoteEditor struct {
	Step, ID, Path, Label string
	Library               bool
	Artist, Title         string
	Text, URL, Status     string
}

func personalDJNotePath(id string) (string, error) {
	if !recordingIDPattern.MatchString(id) {
		return "", fmt.Errorf("a confirmed recording is required")
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "personal-dj-notes", strings.ToLower(id)+".json"), err
}

type personalNoteRecord struct {
	metadata.TrackNote
	Artist string `json:",omitempty"`
	Title  string `json:",omitempty"`
}

func loadPersonalDJNote(id string) (metadata.TrackNote, error) {
	record, err := loadPersonalDJNoteRecord(id)
	return record.TrackNote, err
}

func loadPersonalDJNoteRecord(id string) (personalNoteRecord, error) {
	path, err := personalDJNotePath(id)
	if err != nil {
		return personalNoteRecord{}, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return personalNoteRecord{}, nil
	}
	if err != nil {
		return personalNoteRecord{}, err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 8<<10)
	if err != nil {
		return personalNoteRecord{}, err
	}
	var note personalNoteRecord
	if err := json.Unmarshal(data, &note); err != nil {
		return personalNoteRecord{}, err
	}
	note.Text = cleanStationName(note.Text)
	source, err := remote.URL(note.URL, nil)
	if err != nil || !validPersonalNoteText(note.Text) {
		return personalNoteRecord{}, fmt.Errorf("invalid personal DJ Note for %s", id)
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
	m.PersonalNoteEditor = personalDJNoteEditor{Step: "text", ID: id, Path: path, Text: note.Text, URL: note.URL, Artist: m.EnrichmentMatch.Track.Artist, Title: m.EnrichmentMatch.Track.Title}
	return m
}

func (m model) updatePersonalDJNote(key tea.KeyMsg) model {
	v := &m.PersonalNoteEditor
	if !v.Library && (v.ID != musicBrainzRecordingID(m.EnrichmentMatch.Track) || m.EnrichmentStatus != metadata.MatchAccepted) {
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
			if err := saveStateJSON(v.Path, personalNoteRecord{TrackNote: note, Artist: v.Artist, Title: v.Title}); err != nil {
				v.Status = err.Error()
				return m
			}
			if v.ID == musicBrainzRecordingID(m.EnrichmentMatch.Track) && m.EnrichmentStatus == metadata.MatchAccepted {
				m.PersonalTrackNote = note
				m.showTrackNote(note.Text, time.Now())
			}
			fromLibrary := v.Library
			*v = personalDJNoteEditor{}
			if fromLibrary {
				return m.reloadDJNoteLibrary()
			}
		}
	}
	return m
}

func (m model) renderPersonalDJNote() string {
	v := m.PersonalNoteEditor
	label := v.Label
	if !v.Library {
		label = m.EnrichmentMatch.Track.Artist + " — " + m.EnrichmentMatch.Track.Title
	}
	rows := []string{label}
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

func wrapNoteRows(note metadata.TrackNote, width int) []string {
	if width <= 0 {
		width = 72
	}
	rows := strings.Split(ansi.Wrap(ui.PlainLine(note.Text), width, ""), "\n")
	rows = append(rows, note.Source)
	return append(rows, strings.Split(ansi.Hardwrap(ui.PlainLine(note.URL), width, false), "\n")...)
}
