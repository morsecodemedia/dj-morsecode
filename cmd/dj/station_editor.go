package main

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationEditor struct {
	Catalog              *radio.Catalog
	Before, After        radio.Station
	Field, Input, Status string
	Review               bool
	Offset               int
	Compare              bool
	Endpoint             int
	Classification       stationClassificationReview
}

var stationEditorFields = []struct{ Key, Name string }{
	{"n", "Name"}, {"h", "Homepage"}, {"g", "Schedule URL"}, {"t", "Tags"}, {"u", "Primary URL"}, {"b", "Backup URLs"},
}

func stationEditValue(station radio.Station, key string) string {
	switch key {
	case "n":
		return station.Name
	case "h":
		return station.Homepage
	case "g":
		return station.ScheduleURL
	case "t":
		return strings.Join(station.Tags, ", ")
	case "u":
		return station.StreamURL
	case "b":
		return strings.Join(station.BackupURLs, " ")
	}
	return ""
}

func (m model) openStationEditor(id string) model {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m
	}
	for _, station := range catalog.Stations() {
		if station.ID == id {
			m.Editor = stationEditor{Catalog: catalog, Before: station, After: station}
			return m.leaveCommandMode()
		}
	}
	m.PlaybackStatus = "Station is no longer available."
	return m
}

func (e *stationEditor) applyField() error {
	value := strings.TrimSpace(e.Input)
	switch e.Field {
	case "n":
		if value = cleanStationName(value); value == "" {
			return fmt.Errorf("enter a station name")
		}
		e.After.Name = value
	case "t":
		var tags []string
		for _, raw := range strings.Split(value, ",") {
			if tag := cleanStationName(raw); tag != "" && !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
		e.After.Tags = tags
	case "u", "h", "g":
		if value != "" || e.Field == "u" {
			address, err := remote.URL(value, nil)
			if err != nil {
				return err
			}
			value = address.String()
		}
		if e.Field == "u" {
			e.After.StreamURL = value
		} else if e.Field == "g" {
			e.After.ScheduleURL = value
		} else {
			e.After.Homepage = value
		}
	case "b":
		var backups []string
		for _, raw := range strings.Fields(value) {
			address, err := remote.URL(raw, nil)
			if err != nil {
				return err
			}
			if !slices.Contains(backups, address.String()) {
				backups = append(backups, address.String())
			}
		}
		e.After.BackupURLs = backups
	}
	return nil
}

func (m model) updateStationEditor(key tea.KeyMsg) model {
	e := &m.Editor
	switch {
	case key.String() == "esc":
		if e.Field != "" || e.Review {
			e.Field, e.Status, e.Review = "", "", false
		} else {
			m.Editor = stationEditor{}
		}
	case e.Field != "":
		if key.String() != "enter" {
			e.Input = editLine(e.Input, key)
		} else if err := e.applyField(); err != nil {
			e.Status = err.Error()
		} else {
			e.Field, e.Status = "", ""
		}
	case e.Review:
		switch key.String() {
		case "down", "j":
			e.Offset = min(e.Offset+1, max(0, len(e.changes())-1))
		case "up", "k":
			e.Offset = max(0, e.Offset-1)
		case "s":
			if err := e.Catalog.EditStation(e.Before, e.After); err != nil {
				e.Status = err.Error()
				return m
			}
			radio.Stations = e.Catalog.Stations()
			m.PlaybackStatus = "Saved " + e.After.Name + "."
			m.Editor = stationEditor{}
		}
	case key.String() == "enter":
		if len(e.changes()) == 0 {
			e.Status = "No changes to review."
		} else if slices.Contains(e.After.BackupURLs, e.After.StreamURL) && (e.Before.StreamURL != e.After.StreamURL || !slices.Equal(e.Before.BackupURLs, e.After.BackupURLs)) {
			e.Status = "The primary URL also appears in the backups."
		} else {
			e.Review, e.Offset, e.Status = true, 0, ""
		}
	default:
		for _, field := range stationEditorFields {
			if key.String() == field.Key {
				e.Field, e.Input, e.Status = field.Key, stationEditValue(e.After, field.Key), ""
				break
			}
		}
	}
	return m
}

func (e stationEditor) changes() []string {
	var rows []string
	for _, field := range stationEditorFields {
		before := stationEditValue(e.Before, field.Key)
		after := stationEditValue(e.After, field.Key)
		if before != after {
			rows = append(rows, field.Name, "− "+before, "+ "+after)
		}
	}
	for _, field := range []string{"genre", "moods", "contexts", "energy", "language", "region"} {
		before, after := stationClassificationValue(e.Before, field), stationClassificationValue(e.After, field)
		if before != after {
			rows = append(rows, field, "− "+before, "+ "+after)
		}
	}
	if !reflect.DeepEqual(e.Before.ClassificationEvidence, e.After.ClassificationEvidence) {
		rows = append(rows, "Updated evidence for accepted classification fields.")
	}
	return rows
}

func (m model) renderStationEditor() string {
	e := m.Editor
	if e.Classification.Open {
		return m.renderStationClassification()
	}
	if e.Compare {
		return m.renderEndpointComparison()
	}
	title, footer := "EDIT STATION", "r refresh classification • enter review • esc discard"
	rows := []string{e.Before.ID}
	switch {
	case e.Field != "":
		for _, field := range stationEditorFields {
			if field.Key == e.Field {
				rows = append(rows, field.Name, e.Input+"▏")
			}
		}
		if e.Field == "b" {
			rows = append(rows, "Separate URLs with spaces.")
		}
		footer = "enter apply • ctrl+u clear • esc cancel"
	case e.Review:
		title, footer = "REVIEW STATION CHANGES", "s save • ↑/↓ scroll • esc edit"
		if m.Height > 0 && m.Height <= 8 {
			footer = "s save • ↑/↓ • esc edit"
		}
		reserved := 1
		if e.Status != "" {
			reserved++
		}
		count := m.visibleListRows(footer, reserved)
		changes := e.changes()
		start := min(e.Offset, max(0, len(changes)-count))
		rows = append(rows, changes[start:min(len(changes), start+count)]...)
	default:
		for _, field := range stationEditorFields {
			rows = append(rows, field.Key+" "+field.Name+" • "+stationEditValue(e.After, field.Key))
		}
		if len(e.After.ClassificationEvidence) > 0 {
			for _, field := range reviewedClassificationFields {
				for _, fact := range e.After.ClassificationEvidence[field] {
					date := fact.VerifiedOn
					if date == "" {
						date = "date unknown"
					}
					rows = append(rows, field+" · "+fact.Value+" · "+fact.Source+" · "+date)
				}
			}
		}
	}
	if e.Status != "" {
		rows = append(rows, e.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}

func stationClassificationValue(s radio.Station, field string) string {
	switch field {
	case "genre":
		return s.Genre
	case "tags":
		return strings.Join(s.Tags, ", ")
	case "moods":
		return strings.Join(s.Moods, ", ")
	case "contexts":
		return strings.Join(s.Contexts, ", ")
	case "language":
		return s.Language
	case "region":
		return s.Region
	case "energy":
		if s.Energy > 0 {
			return strconv.Itoa(s.Energy)
		}
	}
	return ""
}
