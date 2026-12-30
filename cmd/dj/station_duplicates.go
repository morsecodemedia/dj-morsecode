package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationDuplicateReview struct {
	Open              bool
	Groups            []stationDuplicateGroup
	Group, Row        int
	ConfirmID, Status string
	Cancel            context.CancelFunc
	Request           uint64
	ReconcileCatalog  *radio.Catalog
	Primary           radio.Station
	ReconcileIDs      []string
	Offset            int
}

type stationDuplicateResults struct {
	Request uint64
	Groups  []stationDuplicateGroup
}

func (m model) openStationDuplicates() model {
	matches := make(map[string]map[string]bool)
	for _, station := range radio.Stations {
		for _, address := range station.Endpoints(radio.StreamPreference{}) {
			addAuditMatch(matches, address, station.ID)
		}
	}
	m.DuplicateReview = stationDuplicateReview{Open: true, Groups: auditDuplicateGroups(matches, "shared configured URL")}
	return m
}

func (m model) updateStationDuplicates(key string) (tea.Model, tea.Cmd) {
	v := &m.DuplicateReview
	if v.ReconcileCatalog != nil {
		switch key {
		case "esc":
			v.ReconcileCatalog = nil
		case "up", "k":
			v.Offset = max(0, v.Offset-1)
		case "down", "j":
			v.Offset = min(v.Offset+1, len(v.Primary.BackupURLs)+len(v.Primary.Aliases))
		case "y":
			if err := v.ReconcileCatalog.ReconcileStations(v.Primary.ID, v.ReconcileIDs); err != nil {
				v.Status = err.Error()
			} else {
				radio.Stations = v.ReconcileCatalog.Stations()
				name := v.Primary.Name
				m = m.openStationDuplicates()
				m.DuplicateReview.Status = "Reconciled stations under " + name + "."
			}
		}
		return m, nil
	}
	if v.ConfirmID != "" {
		switch key {
		case "esc":
			v.ConfirmID = ""
		case "y":
			if station, ok := radio.Find(v.ConfirmID); ok && !m.HiddenStations.Contains(station.ID) {
				m = m.toggleHiddenStation(*station)
				m.DuplicateReview.Status = m.PlaybackStatus
			}
			m.DuplicateReview.ConfirmID = ""
		}
		return m, nil
	}
	switch key {
	case "esc":
		if v.Cancel != nil {
			v.Cancel()
		}
		*v = stationDuplicateReview{}
	case "r":
		if v.Cancel != nil {
			v.Cancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.DuplicateReviewRequest++
		v.Request, v.Cancel = m.DuplicateReviewRequest, cancel
		request := v.Request
		stations := slices.Clone(radio.Stations)
		return m, func() tea.Msg {
			_, groups := inspectStationEndpoints(ctx, stations, nil)
			return stationDuplicateResults{Request: request, Groups: groups}
		}
	case "]", "[":
		if key == "]" {
			v.Group = min(v.Group+1, max(0, len(v.Groups)-1))
		} else {
			v.Group = max(0, v.Group-1)
		}
		v.Row, v.Status = 0, ""
	case "up", "k":
		v.Row = max(0, v.Row-1)
	case "down", "j":
		if len(v.Groups) > 0 {
			v.Row = min(v.Row+1, len(v.Groups[v.Group].IDs)-1)
		}
	case "m":
		if len(v.Groups) > 0 {
			if v.Cancel != nil {
				v.Cancel()
				v.Cancel = nil
				v.Request = 0
			}
			ids := slices.Clone(v.Groups[v.Group].IDs)
			catalog, err := radio.OpenUserCatalog()
			if err == nil {
				v.Primary, err = catalog.PlanStationReconciliation(ids[v.Row], ids)
			}
			if err != nil {
				v.Status = err.Error()
				return m, nil
			}
			v.ReconcileCatalog, v.ReconcileIDs, v.Offset, v.Status = catalog, ids, 0, ""
		}
	case "h":
		if len(v.Groups) > 0 {
			id := v.Groups[v.Group].IDs[v.Row]
			if m.HiddenStations.Contains(id) {
				v.Status = "This station is already hidden."
			} else {
				v.ConfirmID = id
			}
		}
	}
	return m, nil
}

func (m model) renderStationDuplicates() string {
	v := m.DuplicateReview
	const title = "REVIEW STATION DUPLICATES"
	if v.ReconcileCatalog != nil {
		footer := "y reconcile • ↑/↓ scroll • esc back"
		details := []string{"Keep " + v.Primary.Name + " [" + v.Primary.ID + "]", "Existing favorites and history follow these aliases."}
		details = append(details, m.stationReconciliationImpact(v.Primary, v.ReconcileIDs)...)

		for _, id := range v.Primary.Aliases {
			details = append(details, "Alias · "+id)
		}
		for _, address := range v.Primary.BackupURLs {
			details = append(details, "Backup · "+address)
		}
		if v.Status != "" {
			details = append(details, v.Status)
		}
		count := m.visibleListRows(footer, 0)
		start := min(v.Offset, max(0, len(details)-count))
		return ui.RenderWrappedControls(title, details[start:min(start+count, len(details))], m.Width, footer)
	}
	footer := "[/] group • ↑/↓ station • h hide • m reconcile • r check redirects • esc back"
	if v.ConfirmID != "" {
		name := v.ConfirmID
		if station, ok := radio.Find(v.ConfirmID); ok {
			name = station.Name
		}
		return ui.RenderWrappedControls(title, []string{"Hide " + name + "?", "Its favorite and listening history are retained."}, m.Width, "y hide • esc cancel")
	}
	var rows []string
	status := v.Status
	if v.Cancel != nil {
		status = "Checking catalog endpoints for shared redirect destinations…"
	}
	if len(v.Groups) == 0 {
		rows = append(rows, "No duplicate groups found.")
	} else {
		group := v.Groups[v.Group]
		rows = append(rows, fmt.Sprintf("%d/%d · %s", v.Group+1, len(v.Groups), group.Reason), group.Address)
		reserved := 2
		if status != "" {
			reserved++
		}
		budget := m.visibleListRows(footer, reserved)
		count := max(1, budget/2)
		start := min(max(0, v.Row-count/2), max(0, len(group.IDs)-count))
		latestConfirmed := make(map[string]time.Time)
		if m.ObservationHistory != nil {
			for _, outcome := range m.ObservationHistory.StationOutcomes() {
				if outcome.Kind == observation.StationTuneConfirmed && outcome.ObservedAt.After(latestConfirmed[outcome.StationID]) {
					latestConfirmed[outcome.StationID] = outcome.ObservedAt
				}
			}
		}
		for i, id := range group.IDs[start:min(len(group.IDs), start+count)] {
			station, ok := radio.Find(id)
			if !ok {
				continue
			}
			label := station.Name + " · " + id
			if i+start == v.Row {
				label = "▶ " + label
			}
			if m.Favorites.Contains(id) {
				label += " · favorite"
			}
			if m.HiddenStations.Contains(id) {
				label += " · hidden"
			}
			if last := latestConfirmed[id]; !last.IsZero() {
				label += " · listened " + last.Local().Format("Jan 2")
			}
			rows = append(rows, label, station.StreamURL)
		}
		if station, ok := radio.Find(group.IDs[v.Row]); ok {
			rows = append(rows, station.BackupURLs[:min(len(station.BackupURLs), max(0, budget-(len(rows)-2)))]...)
		}
	}
	if status != "" {
		rows = append(rows, status)
	}
	return ui.RenderWrappedControls(title, rows, m.Width, footer)
}

func (m model) stationReconciliationImpact(primary radio.Station, ids []string) []string {
	var favorites, tunes, tracks, follows, offsets, endpointOffsets int
	path, _ := appConfigPath(radioEndpointOffsetsFile)
	configured, _ := readOptionalJSON[map[string]int64](path)
	for _, id := range ids {
		if m.Favorites != nil && m.Favorites.Contains(id) {
			favorites++
		}
		if id != primary.ID {
			if _, ok := radioLyricCorrection(id); ok {
				offsets++
			}
			if station, ok := radio.Find(id); ok {
				for _, address := range station.Endpoints(radio.StreamPreference{}) {
					if _, exists := configured[radioEndpointKey(id, address)]; exists {
						endpointOffsets++
					}
				}
			}
		}
	}
	if m.ObservationHistory != nil {
		for _, event := range m.ObservationHistory.StationOutcomes() {
			if slices.Contains(ids, event.StationID) && event.Kind == observation.StationTuneConfirmed {
				tunes++
			}
		}
		for _, event := range m.ObservationHistory.RadioListens() {
			if slices.Contains(ids, event.StationID) {
				tracks++
			}
		}
	}
	shows, _ := readFollowedRadioShows()
	for _, show := range shows {
		if slices.Contains(ids, show.StationID) {
			follows++
		}
	}
	return []string{fmt.Sprintf("Grouped history · %d tunes · %d tracks · %d favorites", tunes, tracks, favorites),
		fmt.Sprintf("Followed shows to review · %d", follows),
		fmt.Sprintf("Alias settings linked to original station IDs · %d station offsets · %d endpoint offsets", offsets, endpointOffsets)}
}
