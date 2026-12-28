package main

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type listeningReportView struct {
	Open, Editing, Migration bool
	Query, Input, Status     string
	Offset                   int
	DiscoveryRows            []string
	TrailRows                []string
}

func reportMatches(entry observation.ListeningTime, query string) bool {
	for _, token := range strings.Fields(strings.ToLower(query)) {
		field, value, ok := strings.Cut(token, ":")
		if !ok {
			if !matchesDiscovery(token, entry.StationID, entry.MediaKind, entry.SessionID, entry.Day.Format(time.DateOnly)) {
				return false
			}
			continue
		}
		switch field {
		case "station":
			if !strings.Contains(strings.ToLower(entry.StationID), value) {
				return false
			}
		case "type":
			kind := entry.MediaKind
			if entry.StationID != "" {
				kind = "radio"
			}
			if !strings.Contains(strings.ToLower(kind), value) {
				return false
			}
		case "session":
			if value == "" || !strings.HasPrefix(strings.ToLower(entry.SessionID), value) {
				return false
			}
		case "from", "to":
			if _, err := time.Parse(time.DateOnly, value); err != nil {
				return false
			}
			date := entry.Day.Format(time.DateOnly)
			if field == "from" && date < value || field == "to" && date > value {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (m model) filteredTimeReport() []observation.ListeningTime {
	if m.ObservationHistory == nil {
		return nil
	}
	items := m.ObservationHistory.ListeningTimes()
	items = slices.DeleteFunc(items, func(item observation.ListeningTime) bool { return !reportMatches(item, m.ListeningReport.Query) })
	type reportKey struct{ Day, Station, Kind, Session string }
	totals := make(map[reportKey]observation.ListeningTime)
	for _, item := range items {
		key := reportKey{item.Day.Format(time.DateOnly), item.StationID, item.MediaKind, item.SessionID}
		old := totals[key]
		item.Audible += old.Audible
		item.Paused += old.Paused
		item.Buffering += old.Buffering
		totals[key] = item
	}
	items = nil
	for _, item := range totals {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b observation.ListeningTime) int {
		return cmp.Or(b.Day.Compare(a.Day), cmp.Compare(a.StationID, b.StationID), cmp.Compare(a.MediaKind, b.MediaKind), cmp.Compare(a.SessionID, b.SessionID))
	})
	return items
}

func writeListeningContextReport(out io.Writer, rows []observation.ListeningTime) error {
	writer := csv.NewWriter(out)
	_ = writer.Write([]string{"date", "station_id", "media_type", "session", "program", "dj_set", "audible", "paused", "buffering"})
	slices.SortFunc(rows, func(a, b observation.ListeningTime) int {
		return cmp.Or(b.Day.Compare(a.Day), cmp.Compare(a.StationID, b.StationID), cmp.Compare(a.MediaKind, b.MediaKind), cmp.Compare(a.SessionID, b.SessionID), cmp.Compare(a.Program, b.Program), cmp.Compare(a.DJSet, b.DJSet))
	})
	for _, row := range rows {
		_ = writer.Write([]string{row.Day.Format(time.DateOnly), safeCSVReportField(row.StationID), safeCSVReportField(row.MediaKind), safeCSVReportField(row.SessionID),
			safeCSVReportField(row.Program), safeCSVReportField(row.DJSet), row.Audible.String(), row.Paused.String(), row.Buffering.String()})
	}
	writer.Flush()
	return writer.Error()
}

func timeReportName(entry observation.ListeningTime) string {
	if entry.StationID != "" {
		if station, ok := radio.Find(entry.StationID); ok {
			return station.Name
		}
		return entry.StationID
	}
	return entry.MediaKind
}

func writeTimeReport(out io.Writer, entries []observation.ListeningTime) error {
	writer := csv.NewWriter(out)
	_ = writer.Write([]string{"date", "station_id", "media_type", "session", "audible", "paused", "buffering"})
	for _, item := range entries {
		_ = writer.Write([]string{item.Day.Format(time.DateOnly), safeCSVReportField(item.StationID), safeCSVReportField(item.MediaKind), safeCSVReportField(item.SessionID), item.Audible.String(), item.Paused.String(), item.Buffering.String()})
	}
	writer.Flush()
	return writer.Error()
}

func (m model) discoveryMigrations(now time.Time) []string {
	type progression struct {
		First                  time.Time
		Returns, Tracks, Saves int
	}
	byStation := make(map[string]progression)
	saved := make(map[[2]string]time.Time)
	identity := func(artist, title string) [2]string {
		return [2]string{strings.ToLower(strings.TrimSpace(artist)), strings.ToLower(strings.TrimSpace(title))}
	}
	for _, track := range m.savedTracks() {
		saved[identity(track.Artist, track.Title)] = track.SavedAt
	}
	for _, entry := range m.listeningEntries() {
		if entry.StationID == "" {
			continue
		}
		item := byStation[entry.StationID]
		switch entry.Kind {
		case history.KindStation:
			if item.First.IsZero() || entry.PlayedAt.Before(item.First) {
				if !item.First.IsZero() {
					item.Returns++
				}
				item.First = entry.PlayedAt
			} else {
				item.Returns++
			}
		case history.KindTrack:
			item.Tracks++
			if saved[identity(entry.Artist, entry.Title)].After(entry.PlayedAt) {
				item.Saves++
			}
		}
		byStation[entry.StationID] = item
	}
	collected := make(map[string]time.Time)
	if dir, err := stationCollectionsDir(); err == nil {
		collections, _ := readStationCollections(dir)
		for _, collection := range collections {
			info, err := os.Stat(filepath.Join(dir, collection.key()+".json"))
			if err != nil {
				continue
			}
			for _, id := range collection.IDs {
				if info.ModTime().After(collected[id]) {
					collected[id] = info.ModTime()
				}
			}
		}
	}
	var rows []string
	for _, days := range []int{7, 30, 90} {
		var first, returned, qualified, bookmarked, inCollection int
		cutoff := now.AddDate(0, 0, -days)
		for id, item := range byStation {
			if item.First.IsZero() || item.First.Before(cutoff) {
				continue
			}
			first++
			if item.Returns > 0 {
				returned++
			}
			if item.Tracks > 0 {
				qualified++
			}
			if item.Saves > 0 {
				bookmarked++
			}
			if collected[id].After(item.First) {
				inCollection++
			}
		}
		rows = append(rows, fmt.Sprintf("%d days · %d first tunes · %d revisited · %d with qualified tracks · %d with later bookmarks · %d in later-edited collections", days, first, returned, qualified, bookmarked, inCollection))
	}
	return rows
}

func (m model) updateListeningReport(key tea.KeyMsg) model {
	v := &m.ListeningReport
	if v.Editing {
		switch key.String() {
		case "esc":
			v.Editing = false
		case "enter":
			v.Query, v.Editing, v.Offset = v.Input, false, 0
		default:
			v.Input = editLine(v.Input, key)
		}
		return m
	}
	switch key.String() {
	case "esc":
		v.Open = false
	case "/":
		if !v.Migration {
			v.Editing = true
			v.Input = v.Query
		}
	case "t":
		if v.Migration {
			if v.TrailRows == nil {
				v.TrailRows = m.discoveryTrail()
			} else {
				v.TrailRows = nil
			}
			v.Offset = 0
		}
	case "tab":
		v.TrailRows = nil
		v.Migration = !v.Migration
		if v.Migration {
			v.DiscoveryRows = m.discoveryMigrations(time.Now())
		}
		v.Offset = 0
		v.Status = ""
	case "up", "k":
		v.Offset = max(0, v.Offset-1)
	case "down", "j":
		v.Offset++
	case "x":
		if v.Migration {
			return m
		}
		file, err := os.CreateTemp("", "dj-listening-time-*.csv")
		if err != nil {
			v.Status = err.Error()
			return m
		}
		err = writeTimeReport(file, m.filteredTimeReport())
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(file.Name())
			v.Status = err.Error()
		} else {
			v.Status = "Exported " + file.Name()
		}
	}
	return m
}

func (m model) renderListeningReport() string {
	v := m.ListeningReport
	if v.Editing {
		return ui.RenderWrappedControls("FILTER LISTENING TIME", []string{"Filter  " + v.Input + "▏", "station:ID type:music from:YYYY-MM-DD to:YYYY-MM-DD session:ID"}, m.Width, "↵ apply • esc")
	}
	footer := "/ filter • x export CSV • tab discovery • ↑↓ scroll • esc"
	var rows []string
	if v.Migration {
		footer = "tab listening time • t trail/summary • ↑↓ scroll • esc"
		rows = v.DiscoveryRows
		if v.TrailRows != nil {
			rows = v.TrailRows
		}
	} else {
		for _, item := range m.filteredTimeReport() {
			session := item.SessionID
			if len(session) > 8 {
				session = session[:8]
			}
			rows = append(rows, fmt.Sprintf("%s · %s · %s audible · %s paused · %s buffering · %s", item.Day.Format(time.DateOnly), timeReportName(item), item.Audible.Round(time.Second), item.Paused.Round(time.Second), item.Buffering.Round(time.Second), session))
		}
		if len(rows) == 0 {
			rows = append(rows, "No matching measured time.")
		}
	}
	count := m.visibleListRows(footer, 1)
	start := min(v.Offset, max(0, len(rows)-count))
	rows = append(slices.Clone(rows[start:min(len(rows), start+count)]), v.Status)
	return ui.RenderWrappedControls("LISTENING REPORTS", rows, m.Width, footer)
}

func (m model) discoveryTrail() []string {
	entries := slices.Clone(m.listeningEntries())
	slices.SortStableFunc(entries, func(a, b history.Entry) int { return a.PlayedAt.Compare(b.PlayedAt) })
	first := make(map[string]bool)
	saved := m.savedTracks()
	rows := []string{}
	for _, entry := range entries {
		if entry.StationID == "" {
			continue
		}
		event := ""
		switch entry.Kind {
		case history.KindStation:
			event = "Return tune"
			if !first[entry.StationID] {
				event = "First retained tune"
				first[entry.StationID] = true
			}
		case history.KindTrack:
			event = "Qualified · " + entry.Artist + " — " + entry.Title
			if slices.ContainsFunc(saved, func(track observation.SavedTrack) bool {
				return strings.EqualFold(track.Artist, entry.Artist) && strings.EqualFold(track.Title, entry.Title) && track.SavedAt.After(entry.PlayedAt)
			}) {
				event += " · saved later"
			}
		}
		if event != "" {
			rows = append(rows, entry.PlayedAt.Local().Format("Jan 2 15:04")+" · "+entry.StationID+" · "+event)
		}
	}
	slices.Reverse(rows)
	if dir, err := stationCollectionsDir(); err == nil {
		collections, _ := readStationCollections(dir)
		for _, collection := range collections {
			var heard []string
			for _, id := range collection.IDs {
				if first[id] {
					heard = append(heard, id)
				}
			}
			if len(heard) > 0 {
				rows = append(rows, "Collection · "+collection.Name+" · "+strings.Join(heard, ", "))
			}
		}
	}
	if len(rows) == 0 {
		return []string{"No discovery trail yet."}
	}
	return rows
}

func exportListeningTime(path, query string, out io.Writer) error {
	return exportListeningTimeCSV(path, query, out, false)
}

func exportListeningTimeCSV(path, query string, out io.Writer, context bool) error {
	for _, token := range strings.Fields(strings.ToLower(query)) {
		field, value, hasField := strings.Cut(token, ":")
		if !hasField {
			continue
		}
		switch field {
		case "station", "type", "session":
			if value != "" {
				continue
			}
		case "from", "to":
			if _, err := time.Parse(time.DateOnly, value); err == nil {
				continue
			}
		}
		return fmt.Errorf("invalid listening time filter %q", token)
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	m := model{ObservationHistory: sink, ListeningReport: listeningReportView{Query: query}}
	rows := m.filteredTimeReport()
	write := writeTimeReport
	if context {
		rows = slices.DeleteFunc(sink.ListeningTimes(), func(entry observation.ListeningTime) bool { return !reportMatches(entry, query) })
		write = writeListeningContextReport
	}
	file, err := stateFile(path)
	if err != nil {
		return err
	}
	if err := finishStateExport(file, write(file, rows)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Exported %d listening time rows.\n", len(rows))
	return err
}

func safeCSVReportField(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
