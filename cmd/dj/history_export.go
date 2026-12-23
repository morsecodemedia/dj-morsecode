package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type historyExportView struct {
	Open, JSON           bool
	Path, Status, Filter string
	Rows                 []historyExportRow
}

type historyExportRow struct {
	Timestamp time.Time    `json:"timestamp"`
	Type      history.Kind `json:"type"`
	Station   string       `json:"station,omitempty"`
	Artist    string       `json:"artist,omitempty"`
	Title     string       `json:"title,omitempty"`
}

func historyExportLabel(text string) string {
	text = cleanStationName(text)
	address, err := url.Parse(text)
	if filepath.IsAbs(text) || strings.HasPrefix(text, "\\") || (len(text) > 2 && (text[1:3] == ":\\" || text[1:3] == ":/")) ||
		err == nil && address.IsAbs() {
		return ""
	}
	return text
}

func historyExportRows(entries []history.Entry) []historyExportRow {
	rows := make([]historyExportRow, 0, len(entries))
	for _, entry := range entries {
		row := historyExportRow{Timestamp: entry.PlayedAt.UTC(), Type: entry.Kind, Artist: historyExportLabel(entry.Artist), Title: historyExportLabel(entry.Title)}
		if entry.StationID != "" {
			row.Station = historyExportLabel(entry.StationID)
			if station, ok := radio.Find(entry.StationID); ok {
				row.Station = historyExportLabel(station.Name)
			}
		}
		if entry.Kind == history.KindMedia {
			row.Artist = historyExportLabel(entry.Media.Artist)
			title := entry.Media.Title
			if title != "" && (title == entry.Media.Ref.URI || title == entry.Media.Ref.Source.URI ||
				(title == entry.Media.Ref.ID || title == entry.Media.Ref.Name) && strings.ContainsAny(title, "/\\")) {
				title = ""
			}
			row.Title = historyExportLabel(title)
			if row.Title == "" {
				row.Title = string(entry.Media.Kind)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func writeHistoryExport(out io.Writer, rows []historyExportRow, jsonFormat bool) error {
	if jsonFormat {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(rows)
	}
	writer := csv.NewWriter(out)
	if err := writer.Write([]string{"timestamp", "type", "station", "artist", "title"}); err != nil {
		return err
	}
	cell := func(value string) string {
		if value != "" && strings.ContainsRune("=+-@", rune(value[0])) {
			return "'" + value
		}
		return value
	}
	for _, row := range rows {
		if err := writer.Write([]string{row.Timestamp.Format(time.RFC3339Nano), string(row.Type), cell(row.Station), cell(row.Artist), cell(row.Title)}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func (m model) openHistoryExport() model {
	filter := historyFilters[m.ListeningHistoryFilter].label
	if m.HistorySearch.Query != "" {
		filter += " · " + m.HistorySearch.Query
	}
	m.HistoryExport = historyExportView{Open: true, Filter: filter, Rows: historyExportRows(m.filteredListeningEntries())}
	return m
}

func (m model) updateHistoryExport(key tea.KeyMsg) model {
	v := &m.HistoryExport
	switch key.String() {
	case "esc":
		*v = historyExportView{}
	case "tab":
		v.JSON = !v.JSON
	case "enter":
		path := strings.TrimSpace(v.Path)
		if path == "" {
			return m
		}
		file, err := stateFile(path)
		if err == nil {
			err = finishStateExport(file, writeHistoryExport(file, v.Rows, v.JSON))
		}
		if err != nil {
			v.Status = err.Error()
			return m
		}
		v.Status = fmt.Sprintf("Exported %d history entries.", len(v.Rows))
		v.Path = ""
	default:
		v.Path = editLine(v.Path, key)
	}
	return m
}

func (m model) renderHistoryExport() string {
	v := m.HistoryExport
	format := "CSV"
	if v.JSON {
		format = "JSON"
	}
	rows := []string{fmt.Sprintf("%s · %d entries · %s", format, len(v.Rows), v.Filter), "New file · " + v.Path + "▏"}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("EXPORT LISTENING HISTORY", rows, m.Width, "tab format • enter export • esc back")
}
