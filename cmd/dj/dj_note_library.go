package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type djNoteEntry struct {
	ID, Artist, Title string
	Note              metadata.TrackNote
	Personal          bool
}

type djNoteLibrary struct {
	Open, Detail, Searching, ConfirmDelete bool
	Edition                                int
	Query, Input, Status                   string
	Index, Offset                          int
	Items                                  []djNoteEntry
}

func (m model) openDJNoteLibrary() model {
	m = m.leaveCommandMode()
	m.NoteLibrary = djNoteLibrary{Open: true}
	return m.reloadDJNoteLibrary()
}

func (m model) reloadDJNoteLibrary() model {
	v := &m.NoteLibrary
	v.Items = nil
	labels := make(map[string][2]string)
	if m.ObservationHistory != nil {
		for _, listen := range m.ObservationHistory.RadioListens() {
			id := strings.ToLower(listen.RecordingID)
			if recordingIDPattern.MatchString(id) {
				labels[id] = [2]string{listen.Artist, listen.Title}
			}
		}
	}
	if id := musicBrainzRecordingID(m.EnrichmentMatch.Track); id != "" && m.EnrichmentStatus == metadata.MatchAccepted {
		labels[id] = [2]string{m.EnrichmentMatch.Track.Artist, m.EnrichmentMatch.Track.Title}
	}
	notes, err := personalNotes()
	if err != nil {
		v.Status = err.Error()
	}
	seen := make(map[string]bool)
	for _, entry := range notes {
		label := labels[entry.ID]
		if entry.Title != "" {
			label = [2]string{entry.Artist, entry.Title}
		}
		v.Items = append(v.Items, djNoteEntry{entry.ID, label[0], label[1], entry.Note, true})
	}
	if m.ObservationHistory != nil {
		for _, listen := range m.ObservationHistory.RadioListens() {
			id := strings.ToLower(listen.RecordingID)
			if story, found := djStories[id]; found && !seen[id] {
				seen[id] = true
				for _, fact := range append([]metadata.TrackNote{story}, additionalDJStories[id]...) {
					v.Items = append(v.Items, djNoteEntry{id, listen.Artist, listen.Title, fact, false})
				}
			}
		}
	}
	slices.SortStableFunc(v.Items, func(a, b djNoteEntry) int {
		return strings.Compare(strings.ToLower(a.label()), strings.ToLower(b.label()))
	})
	v.Index = min(v.Index, max(0, len(v.filtered())-1))
	return m
}

func (e djNoteEntry) label() string {
	if e.Title == "" {
		return e.ID
	}
	return strings.Trim(e.Artist+" — "+e.Title, " —")
}

func (v djNoteLibrary) filtered() []djNoteEntry {
	var results []djNoteEntry
	items := v.Items
	if v.Edition == 1 {
		items = []djNoteEntry{
			{"d836830d-fb62-41b1-bc2a-fc899d1c99cc", "The Shins", "New Slang", djStories["d836830d-fb62-41b1-bc2a-fc899d1c99cc"], false},
			{"6d2a3c6b-bc24-46b2-bdac-2a39fae954a1", "Death Cab for Cutie", "El Dorado", djStories["6d2a3c6b-bc24-46b2-bdac-2a39fae954a1"], false},
			{"576b93a0-74ab-4b53-bb19-aa3da3c783da", "The War on Drugs", "I Don’t Live Here Anymore", djStories["576b93a0-74ab-4b53-bb19-aa3da3c783da"], false},
		}
	}
	if v.Edition == 2 {
		items = []djNoteEntry{
			{"ba930f88-6c26-4ca1-9c94-c466feb80798", "Vampire Weekend", "Harmony Hall", djStories["ba930f88-6c26-4ca1-9c94-c466feb80798"], false},
			{"a1703857-b739-4bba-9842-5d1390c1cbf3", "The National", "Sea of Love", djStories["a1703857-b739-4bba-9842-5d1390c1cbf3"], false},
			{"d12fbc3d-87d8-4bcb-920a-5b3914c7a8f5", "Fleet Foxes", "Can I Believe You", djStories["d12fbc3d-87d8-4bcb-920a-5b3914c7a8f5"], false},
		}
	}

	if v.Edition == 3 {
		items = []djNoteEntry{
			{"276942c0-bbad-4e14-ac8e-6be5154c2d1a", "The Postal Service", "Such Great Heights", djStories["276942c0-bbad-4e14-ac8e-6be5154c2d1a"], false},
			{"456133fb-97d3-4572-b7b8-e4d57a8fa175", "Neko Case", "People Got a Lotta Nerve", djStories["456133fb-97d3-4572-b7b8-e4d57a8fa175"], false},
			{"81d53b65-6f7b-4b9f-86c9-2864536fde34", "Wilco", "Ashes of American Flags", djStories["81d53b65-6f7b-4b9f-86c9-2864536fde34"], false},
		}
	}

	if v.Edition == 4 {
		items = []djNoteEntry{{"d4e0a590-e461-499a-8f62-b595b6c65ada", "R.E.M.", "Losing My Religion", djStories["d4e0a590-e461-499a-8f62-b595b6c65ada"], false}}
	}

	if v.Edition == 5 {
		recordings := []struct{ id, artist, title string }{
			{"7563cdc1-4fc1-4c94-a846-5029b81e9f37", "Semisonic", "Closing Time"},
			{"c7f49e89-1368-4e97-8a59-9829b59e7bb5", "The Dream Academy", "Life in a Northern Town"},
			{"15e883d4-a77c-4bc8-aa2b-42209946b42e", "Peggy Lee", "Fever"},
			{"66908b7f-050f-4e8d-82b0-a768a3d80c63", "Fleetwood Mac", "Go Your Own Way"},
			{"d4e0a590-e461-499a-8f62-b595b6c65ada", "R.E.M.", "Losing My Religion"},
		}
		items = nil
		for _, recording := range recordings {
			for _, note := range append([]metadata.TrackNote{djStories[recording.id]}, additionalDJStories[recording.id]...) {
				items = append(items, djNoteEntry{recording.id, recording.artist, recording.title, note, false})
			}
		}
	}

	if v.Edition == 6 {
		items = nil
		for _, entry := range (djNoteLibrary{Edition: 1}).filtered() {
			items = append(items, entry)
			for _, note := range additionalDJStories[entry.ID] {
				featured := entry
				featured.Note = note
				items = append(items, featured)
			}
		}
	}

	if v.Edition == 7 {
		items = nil
		for _, entry := range []djNoteEntry{
			{ID: "259f2ce9-e3a6-47f1-9c55-199d74d63661", Artist: "R.E.M.", Title: "Try Not to Breathe"},
			{ID: "37c3ca42-5737-4f68-8679-6940983733bb", Artist: "The Killers", Title: "Rut"},
			{ID: "f0b167f5-1456-4d8f-8216-532e30617c37", Artist: "Beabadoobee", Title: "Coming Home"},
		} {
			entry.Note = djStories[entry.ID]
			items = append(items, entry)
			for _, note := range additionalDJStories[entry.ID] {
				entry.Note = note
				items = append(items, entry)
			}
		}
	}

	for _, entry := range items {
		if matchesDiscovery(v.Query, entry.label(), entry.Note.Text, entry.Note.Source, entry.ID) {
			results = append(results, entry)
		}
	}
	return results
}

func (m model) updateDJNoteLibrary(key tea.KeyMsg) model {
	v := &m.NoteLibrary
	if v.Searching {
		switch key.String() {
		case "esc":
			v.Searching = false
		case "enter":
			v.Query, v.Index, v.Searching = v.Input, 0, false
		default:
			v.Input = editLine(v.Input, key)
		}
		return m
	}
	if key.String() == "tab" && !v.Detail && !v.ConfirmDelete {
		v.Edition = (v.Edition + 1) % 8
		v.Index = 0
		v.Query = ""
		return m
	}
	items := v.filtered()
	var selected djNoteEntry
	if len(items) > 0 {
		selected = items[v.Index]
	}
	if v.ConfirmDelete {
		switch key.String() {
		case "esc":
			v.ConfirmDelete = false
		case "y":
			path, err := personalDJNotePath(selected.ID)
			if err == nil {
				err = os.Remove(path)
			}
			if err != nil && !os.IsNotExist(err) {
				v.Status = err.Error()
				return m
			}
			if selected.ID == musicBrainzRecordingID(m.EnrichmentMatch.Track) {
				m.PersonalTrackNote = metadata.TrackNote{}
			}
			v.ConfirmDelete, v.Detail, v.Status = false, false, "Personal note removed."
			return m.reloadDJNoteLibrary()
		}
		return m
	}
	switch key.String() {
	case "esc":
		if v.Detail {
			v.Detail = false
		} else {
			v.Open = false
		}
	case "/":
		if !v.Detail {
			v.Searching, v.Input = true, v.Query
		}
	case "up", "k":
		if v.Detail {
			v.Offset = max(0, v.Offset-1)
		} else {
			v.Index = max(0, v.Index-1)
		}
	case "down", "j":
		if v.Detail {
			v.Offset = min(v.Offset+1, max(0, len(m.noteDetailRows(selected))-1))
		} else {
			v.Index = min(v.Index+1, max(0, len(items)-1))
		}
	case "enter":
		v.Detail, v.Offset = len(items) > 0, 0
	case "d":
		v.ConfirmDelete = selected.Personal
	case "e":
		if selected.Personal {
			path, err := personalDJNotePath(selected.ID)
			if err != nil {
				v.Status = err.Error()
				return m
			}
			m.PersonalNoteEditor = personalDJNoteEditor{Step: "text", ID: selected.ID, Path: path, Text: selected.Note.Text, URL: selected.Note.URL, Library: true, Label: selected.label(), Artist: selected.Artist, Title: selected.Title}
		}
	}
	return m
}

func (m model) noteDetailRows(entry djNoteEntry) []string {
	return append([]string{entry.label(), "MusicBrainz · " + entry.ID}, wrapNoteRows(entry.Note, m.Width)...)
}

func (m model) renderDJNoteLibrary() string {
	v := m.NoteLibrary
	title := "DJ NOTES LIBRARY"
	switch v.Edition {
	case 1:
		title = "FROM DEMO TO RECORD"
	case 2:
		title = "RECORDED TOGETHER"
	case 3:
		title = "FROM THE LABEL ARCHIVES"
	case 4:
		title = "FROM THE RECORDING SESSION"
	case 5:
		title = "MORE FROM THE RECORDING"
	case 6:
		title = "INSIDE THE ARRANGEMENT"
	case 7:
		title = "INSTRUMENTS AND OVERDUBS"
	}
	items := v.filtered()
	footer := "/ search • enter details • e edit • d delete • tab edition/library • esc back"
	var rows []string
	switch {
	case v.Searching:
		rows, footer = []string{v.Input + "▏"}, "enter search • esc cancel"
	case v.ConfirmDelete:
		rows, footer = []string{fmt.Sprintf("Delete the personal note for %s?", items[v.Index].label())}, "y delete • esc cancel"
	case v.Detail && len(items) > 0:
		footer = "↑/↓ scroll • esc list"
		if items[v.Index].Personal {
			footer = "e edit • d delete • " + footer
		}
		all := m.noteDetailRows(items[v.Index])
		count := m.visibleListRows(footer, 1)
		start := min(v.Offset, max(0, len(all)-count))
		rows = all[start:min(start+count, len(all))]
	default:
		if len(items) == 0 {
			rows = append(rows, "No matching DJ Notes.")
		}
		count := m.visibleListRows(footer, 1)
		start := min(max(0, v.Index-count/2), max(0, len(items)-count))
		for i, entry := range items[start:min(start+count, len(items))] {
			label := entry.label() + " · " + entry.Note.Text
			if i+start == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
