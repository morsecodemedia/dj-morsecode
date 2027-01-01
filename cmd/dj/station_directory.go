package main

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

var importFields = []string{"name", "genre", "tags", "moods", "contexts", "energy"}

type stationDirectory struct {
	Open, Loading, Searching       bool
	Provider, Field, Index, Offset int
	Request                        uint64
	Query, Status, Edit, Value     string
	Results                        []directoryStation
	Draft                          *stationImportDraft
	Evidence                       []string
	Cancel                         context.CancelFunc
	StopPreview                    context.CancelFunc
	PreviewEvents                  <-chan stationPreviewMsg
	PreviewID                      uint64
	PreviewStatus                  string
	RestoreAudio                   bool
}

type directoryMsg struct {
	Request  uint64
	Results  directoryResults
	Draft    *stationImportDraft
	Evidence []string
	Err      error
}

func (m model) openStationDirectory() model {
	m = m.leaveCommandMode()
	m.stopStationPreview()
	m.Directory = stationDirectory{Open: true, Searching: true, Request: m.Directory.Request + 1, PreviewID: m.Directory.PreviewID}
	return m
}

func (m model) updateDirectoryResult(msg directoryMsg) model {
	d := &m.Directory
	if !d.Open || d.Request != msg.Request {
		return m
	}
	if d.Cancel != nil {
		d.Cancel()
		d.Cancel = nil
	}
	d.Loading = false
	d.Status = ""
	if msg.Err != nil {
		d.Status = msg.Err.Error()
		return m
	}
	if msg.Draft != nil {
		d.Draft, d.Evidence, d.Offset = msg.Draft, msg.Evidence, 0
	} else {
		d.Results, d.Index = msg.Results.Stations, 0
		if len(d.Results) == 0 {
			d.Status = "No stations found."
		}
		if msg.Results.Notice != "" {
			d.Status = strings.TrimSpace(d.Status + " " + msg.Results.Notice)
		}
	}
	return m
}

func (m model) updateDirectoryKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	d := &m.Directory
	switch key.String() {
	case "esc":
		if d.Edit != "" {
			d.Edit = ""
			return m, nil
		}
		if d.Draft != nil {
			m.stopStationPreview()
			d.Draft = nil
			d.Status, d.PreviewStatus = "", ""
			return m, nil
		}
		if d.Loading {
			if d.Cancel != nil {
				d.Cancel()
				d.Cancel = nil
			}
			d.Request++
			d.Loading = false
			d.Status = ""
			return m, nil
		}
		if d.Searching && len(d.Results) > 0 {
			d.Searching = false
			return m, nil
		}
		d.Open = false
		return m, nil
	}
	if d.Loading {
		return m, nil
	}
	if d.Draft != nil {
		if d.Edit == "" && key.String() == "p" {
			return m.toggleStationPreview()
		}
		return m.updateDirectoryReview(key), nil
	}
	if key.String() == "ctrl+p" {
		d.Provider = (d.Provider + 1) % len(stationDirectories)
		d.Field, d.Index, d.Results, d.Status = 0, 0, nil, ""
		d.Searching = true
		return m, nil
	}
	provider := stationDirectories[d.Provider]
	if d.Searching {
		switch key.String() {
		case "tab":
			d.Field = (d.Field + 1) % len(provider.Fields)
		case "enter":
			if strings.TrimSpace(d.Query) == "" {
				return m, nil
			}
			ctx, cancel := context.WithCancel(context.Background())
			d.Request++
			d.Cancel = cancel
			request, field, query := d.Request, provider.Fields[d.Field], d.Query
			d.Searching, d.Loading, d.Status = false, true, "Searching "+provider.Name+"…"
			return m, func() tea.Msg {
				results, err := provider.search(ctx, field, query)
				return directoryMsg{Request: request, Results: results, Err: err}
			}
		default:
			d.Query = editLine(d.Query, key)
		}
		return m, nil
	}
	switch key.String() {
	case "/":
		d.Searching = true
	case "up", "k":
		d.Index = max(0, d.Index-1)
	case "down", "j":
		d.Index = min(d.Index+1, max(0, len(d.Results)-1))
	case "enter":
		if len(d.Results) == 0 {
			d.Searching = true
			return m, nil
		}
		selected, results := d.Results[d.Index], d.Results
		d.Request++
		request := d.Request
		d.Loading, d.Status = true, "Collecting station evidence…"
		return m, func() tea.Msg {
			selected := withDirectoryBackup(selected, results)
			var output bytes.Buffer
			draft, err := prepareStationImport(selected.URL, selected.Homepage, &output, &selected)
			if err != nil {
				return directoryMsg{Request: request, Err: err}
			}
			return directoryMsg{Request: request, Draft: &draft, Evidence: strings.Split(strings.TrimSpace(output.String()), "\n")}
		}
	}
	return m, nil
}

func (d stationImportDraft) values(field string) []string {
	p := d.Proposal
	switch field {
	case "name":
		return []string{p.Name}
	case "genre":
		return []string{p.Genre}
	case "tags":
		return p.Tags
	case "moods":
		return p.Moods
	case "contexts":
		return p.Contexts
	case "language":
		return []string{p.Language}
	case "region":
		return []string{p.Region}
	case "energy":
		if p.Energy > 0 {
			return []string{strconv.Itoa(p.Energy)}
		}
	}
	return nil
}

func (d stationImportDraft) reviewedFields() map[string][]radio.FieldEvidence {
	fields := make(map[string][]radio.FieldEvidence)
	for _, field := range importFields {
		for _, value := range d.values(field) {
			if value == "" {
				continue
			}
			found := false
			for _, entry := range d.Evidence[field] {
				if entry.Value == value {
					fields[field] = append(fields[field], entry)
					found = true
				}
			}
			if !found {
				fields[field] = append(fields[field], radio.FieldEvidence{Value: value, Source: "Manual review"})
			}
		}
	}
	d.metadataEvidence(fields)
	return fields
}

func (m model) updateDirectoryReview(key tea.KeyMsg) model {
	d := &m.Directory
	draft := *d.Draft
	if d.Edit != "" {
		if key.String() != "enter" {
			d.Value = editLine(d.Value, key)
			return m
		}
		value := cleanStationName(d.Value)
		p := &draft.Proposal
		switch d.Edit {
		case "name":
			if value != "" {
				p.Name = value
			}
		case "genre":
			if value == "-" {
				value = ""
			}
			p.Genre = value
		case "energy":
			if value == "-" || value == "" {
				p.Energy = 0
			} else {
				level, err := strconv.Atoi(value)
				if err != nil || level < 1 || level > 5 {
					d.Status = "Choose energy from 1 to 5."
					return m
				}
				p.Energy = level
			}
		default:
			var notice bytes.Buffer
			current := draft.values(d.Edit)
			if value == "" {
				value = "-"
			}
			values := editTerms(value, current, draft.Vocabulary[d.Edit], &notice)
			if notice.Len() > 0 {
				d.Status = strings.TrimSpace(notice.String())
				return m
			}
			switch d.Edit {
			case "tags":
				p.Tags = values
			case "moods":
				p.Moods = values
			case "contexts":
				p.Contexts = values
			}
		}
		d.Draft = &draft
		d.Edit, d.Status = "", ""
		return m
	}
	switch key.String() {
	case "h", "l", "i", "b":
		draft.toggleMetadata(key.String())
		d.Draft = &draft
	case "u":
		if draft.NameSuggestion != nil {
			draft.Proposal.Name = draft.NameSuggestion.Value
			draft.Evidence["name"] = append(draft.Evidence["name"], *draft.NameSuggestion)
			draft.NameSuggestion = nil
			d.Draft = &draft
		}
	case "up", "k":
		d.Offset = max(0, d.Offset-1)
	case "down", "j":
		d.Offset = min(d.Offset+1, max(0, len(d.reviewRows())-m.stationReviewVisibleRows()))
	case "s":
		station, _, err := saveStationProposal(draft.Proposal, draft.reviewedFields())
		if err != nil {
			d.Status = err.Error()
			return m
		}
		radio.Stations = append(radio.Stations, station)
		m.stopStationPreview()
		d.PreviewStatus = ""
		d.Draft = nil
		d.Status = "Saved " + station.Name + " to the station catalog."
	default:
		field := map[string]string{"n": "name", "g": "genre", "a": "tags", "m": "moods", "c": "contexts", "y": "energy"}[key.String()]
		if field != "" {
			d.Edit, d.Value, d.Status = field, strings.Join(draft.values(field), ", "), ""
		}
	}
	return m
}

func (d stationDirectory) reviewRows() []string {
	var rows []string
	if suggested := d.Draft.NameSuggestion; suggested != nil {
		rows = append(rows, "Current name  "+d.Draft.Proposal.Name, "Suggested name  "+suggested.Value+" • "+suggested.Source, "u use suggested name")
	}
	rows = append(rows, d.Evidence...)
	rows = append(rows, d.Draft.metadataRows()...)
	reviewed := d.Draft.reviewedFields()
	for _, field := range importFields {
		rows = append(rows, field+"  "+strings.Join(d.Draft.values(field), ", "))
		for _, entry := range reviewed[field] {
			line := fmt.Sprintf("  %s • %s", entry.Value, entry.Source)
			if entry.Text != "" && entry.Text != entry.Value {
				line += " • " + entry.Text
			}
			rows = append(rows, line)
		}
	}
	return rows
}

const stationReviewControls = "n name • g genre • a tags • m moods • c contexts • y energy • ↑/↓ scroll"

func (m model) stationReviewVisibleRows() int {
	reserved := len(ui.ControlLines(stationReviewControls, m.Width))
	if m.Directory.PreviewStatus != "" {
		reserved++
	}
	return max(1, m.infoListRows()-2-reserved)
}

func (m model) renderStationDirectory() string {
	d := m.Directory
	provider := stationDirectories[d.Provider]
	title, footer := strings.ToUpper(provider.Name), "/ search • ctrl+p directory • enter review • esc back"
	rows := []string{}
	count := max(1, m.infoListRows()-2)
	switch {
	case d.Edit != "":
		title, footer = "EDIT STATION", "enter apply • ctrl+u clear • esc cancel"
		rows = append(rows, d.Edit+"  "+d.Value+"▏")
	case d.Draft != nil:
		title, footer = "REVIEW STATION", "p preview/stop • s save • esc discard"
		if d.Draft.NameSuggestion != nil {
			footer = "u use name • " + footer
		}
		all := d.reviewRows()
		if d.PreviewStatus != "" {
			rows = append(rows, d.PreviewStatus)
		}
		rows = append(rows, ui.ControlLines(stationReviewControls, m.Width)...)
		count = m.stationReviewVisibleRows()
		start := min(d.Offset, max(0, len(all)-count))
		rows = append(rows, all[start:min(len(all), start+count)]...)
	case d.Searching:
		footer = "ctrl+p directory • tab change field • enter search • esc back"
		rows = append(rows, provider.Fields[d.Field]+"  "+d.Query+"▏")
	default:
		start := min(max(0, d.Index-count/2), max(0, len(d.Results)-count))
		for i, result := range d.Results[start:min(len(d.Results), start+count)] {
			prefix := "  "
			if i+start == d.Index {
				prefix = "▶ "
			}
			row := prefix + ui.PlainLine(result.Name)
			if details := result.resultDetails(); details != "" {
				row += " • " + details
			}
			rows = append(rows, row)
		}
	}
	if d.Status != "" {
		rows = append(rows, d.Status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}
