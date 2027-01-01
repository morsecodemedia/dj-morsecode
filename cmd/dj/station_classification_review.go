package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

var reviewedClassificationFields = []string{"name", "genre", "tags", "moods", "contexts", "energy", "language", "region"}

func stationLocaleEvidence(evidence []stationEvidence) map[string][]radio.FieldEvidence {
	fields := make(map[string][]radio.FieldEvidence)
	for _, fact := range evidence {
		var field, value string
		switch {
		case fact.source == "Publisher HTML language":
			field, value = "language", radio.StationLanguage(fact.text)
		case strings.HasSuffix(fact.source, " country code"):
			field, value = "region", radio.StationRegion(fact.text)
		}
		if value != "" {
			fields[field] = append(fields[field], radio.FieldEvidence{Value: value, Source: fact.source, Text: fact.text})
		}
	}
	return fields
}

func localeValues(evidence []radio.FieldEvidence) []string {
	var values []string
	for _, item := range evidence {
		if !slices.Contains(values, item.Value) {
			values = append(values, item.Value)
		}
	}
	return values
}

func suggestRefreshLocale(evidence []radio.FieldEvidence, fields map[string][]radio.FieldEvidence, field string) string {
	values := localeValues(evidence)
	if len(values) != 1 {
		return ""
	}
	fields[field] = evidence
	return values[0]
}

type stationClassificationReview struct {
	Open, Loading bool
	Request       uint64
	Index, Offset int
	Draft         *stationImportDraft
	Status        string
	Accepted      map[string]bool
}

type stationClassificationResult struct {
	Request uint64
	Draft   *stationImportDraft
	Err     error
}

func (m model) updateStationClassification(key string) (tea.Model, tea.Cmd) {
	e := &m.Editor
	v := &e.Classification
	if !v.Open {
		m.StationClassificationRequest++
		request, station := m.StationClassificationRequest, e.After
		*v = stationClassificationReview{Open: true, Loading: true, Request: request, Accepted: make(map[string]bool)}
		return m, func() tea.Msg {
			draft, err := prepareStationEvidence(station.StreamURL, station.Homepage, io.Discard, nil, station.ID)
			return stationClassificationResult{Request: request, Draft: &draft, Err: err}
		}
	}
	if key == "esc" {
		*v = stationClassificationReview{}
		return m, nil
	}
	if v.Loading || v.Draft == nil || v.Status != "" {
		return m, nil
	}
	switch key {
	case "up", "k":
		v.Index, v.Offset = max(0, v.Index-1), 0
	case "down", "j":
		v.Index, v.Offset = min(v.Index+1, len(reviewedClassificationFields)-1), 0
	case "[":
		v.Offset = max(0, v.Offset-1)
	case "]":
		v.Offset = min(v.Offset+1, max(0, len(v.fieldEvidence())-1))
	case " ":
		field := reviewedClassificationFields[v.Index]
		if v.suggestedValue(field) != "" {
			v.Accepted[field] = !v.Accepted[field]
		}
	case "enter":
		e.After = v.apply(e.After)
		*v = stationClassificationReview{}
		if len(e.changes()) > 0 {
			e.Review, e.Offset, e.Status = true, 0, ""
		}
	}
	return m, nil
}

func (v stationClassificationReview) suggestedValue(field string) string {
	return strings.TrimSpace(strings.Join(v.Draft.values(field), ", "))
}

func (v stationClassificationReview) fieldEvidence() []string {
	field := reviewedClassificationFields[v.Index]
	var rows []string
	for _, detail := range v.Draft.Evidence[field] {
		rows = append(rows, describeStationFieldEvidence(detail))
	}
	if field == "genre" || field == "tags" {
		rows = append(rows, v.Draft.RecordingEvidence...)
	}
	return rows
}

func (v stationClassificationReview) apply(s radio.Station) radio.Station {
	next := v.Draft.Proposal
	evidence := maps.Clone(s.ClassificationEvidence)
	if evidence == nil {
		evidence = make(map[string][]radio.FieldEvidence)
	}
	for _, field := range reviewedClassificationFields {
		if !v.Accepted[field] || v.suggestedValue(field) == "" {
			continue
		}
		switch field {
		case "name":
			s.Name = next.Name
		case "genre":
			s.Genre = next.Genre
		case "tags":
			s.Tags = slices.Clone(next.Tags)
		case "moods":
			s.Moods = slices.Clone(next.Moods)
		case "contexts":
			s.Contexts = slices.Clone(next.Contexts)
		case "energy":
			s.Energy = next.Energy
		case "language":
			s.Language = next.Language
		case "region":
			s.Region = next.Region
		}
		var current []radio.FieldEvidence
		for _, detail := range v.Draft.Evidence[field] {
			if slices.Contains(v.Draft.values(field), detail.Value) {
				detail.VerifiedOn = time.Now().UTC().Format(time.DateOnly)
				current = append(current, detail)
			}
		}
		if len(current) == 0 {
			delete(evidence, field)
		} else {
			evidence[field] = current
		}
	}
	if len(evidence) > 0 || s.ClassificationEvidence != nil {
		s.ClassificationEvidence = evidence
	}
	return s
}

func (m model) renderStationClassification() string {
	e := m.Editor
	v := e.Classification
	const title = "REFRESH STATION CLASSIFICATION"
	if v.Loading {
		return ui.RenderWrappedControls(title, []string{"Gathering station evidence…"}, m.Width, "esc back")
	}
	if v.Status != "" || v.Draft == nil {
		return ui.RenderWrappedControls(title, []string{v.Status}, m.Width, "esc back")
	}
	field := reviewedClassificationFields[v.Index]
	before := stationClassificationValue(e.After, field)
	if field == "name" {
		before = e.After.Name
	}
	mark := "○"
	if v.Accepted[field] {
		mark = "✓"
	}
	rows := []string{fmt.Sprintf("%s %s (%d/%d)", mark, field, v.Index+1, len(reviewedClassificationFields)), "Saved · " + before}
	value := v.suggestedValue(field)
	if value == "" {
		value = "No suggestion"
	}
	rows = append(rows, "Suggested · "+value)
	footer := "↑/↓ field • space accept • [/] evidence • enter review • esc back"
	evidence := v.fieldEvidence()
	count := m.visibleListRows(footer, len(rows))
	start := min(v.Offset, max(0, len(evidence)-count))
	rows = append(rows, evidence[start:min(start+count, len(evidence))]...)
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
