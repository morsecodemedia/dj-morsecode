package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type stationFacet struct {
	kind  string
	value string
}

func preferenceFacets(station radio.Station) []stationFacet {
	var facets []stationFacet
	if genre := strings.TrimSpace(station.Genre); genre != "" {
		facets = append(facets, stationFacet{"genre", strings.ToLower(genre)})
	}
	for _, raw := range station.Tags {
		if tag := strings.TrimSpace(raw); tag != "" {
			facets = append(facets, stationFacet{"tag", strings.ToLower(tag)})
		}
	}
	return facets
}

type stationPreferences struct {
	qualified map[string]int
	favorites *radio.Favorites
	reduced   *radio.StationMarks
	facets    map[stationFacet]map[string]int
}

func buildStationPreferences(listens []observation.RadioTrackListen, favorites *radio.Favorites) stationPreferences {
	preferences := stationPreferences{
		qualified: make(map[string]int), favorites: favorites, facets: make(map[stationFacet]map[string]int),
	}
	for _, listen := range listens {
		preferences.qualified[listen.StationID] = min(3, preferences.qualified[listen.StationID]+1)
	}
	for _, station := range radio.Stations {
		if count := preferences.qualified[station.ID]; count > 0 {
			for _, facet := range preferenceFacets(station) {
				if preferences.facets[facet] == nil {
					preferences.facets[facet] = make(map[string]int)
				}
				preferences.facets[facet][station.ID] = count
			}
		}
	}
	return preferences
}

func (p stationPreferences) weight(station radio.Station) (int, []string) {
	weight := 10
	var reasons []string
	if p.reduced.Contains(station.ID) {
		weight = 1
		reasons = append(reasons, "Your less like this feedback lowered this station’s automatic selection weight.")
	}
	if count := p.qualified[station.ID]; count > 0 {
		weight += min(3, count)
		reasons = append(reasons, "Qualified listens on this station increased its selection weight.")
	}
	if p.favorites.Contains(station.ID) {
		weight += 3
		reasons = append(reasons, "Favorite station increased its selection weight.")
	}
	for _, facet := range preferenceFacets(station) {
		count := 0
		for id, plays := range p.facets[facet] {
			if id != station.ID {
				count += plays
			}
			if count >= 2 {
				return weight + 2, append(reasons, fmt.Sprintf("Qualified listens on other stations boosted the %s %q.", facet.kind, facet.value))
			}
		}
	}
	return weight, reasons
}

func weightedStation(candidates []radio.Station, weightFor func(radio.Station) int, draw func(int) int) (radio.Station, bool) {
	if len(candidates) == 0 {
		return radio.Station{}, false
	}
	weights := make([]int, len(candidates))
	total := 0
	for i, station := range candidates {
		weights[i] = weightFor(station)
		total += weights[i]
	}
	ticket := draw(total)
	for i, weight := range weights {
		if ticket < weight {
			return candidates[i], true
		}
		ticket -= weight
	}
	return radio.Station{}, false
}

func (m model) chooseProgrammedStation(intent radio.Intent, exclude []string) (radio.Station, []string, bool) {
	return m.chooseProgrammedStationWithTrace(intent, exclude, nil)
}

type stationSelectionTrace struct {
	weights     map[string]int
	constrained map[string]bool
	cooling     []string
	recency     int
}

func (m model) chooseProgrammedStationWithTrace(intent radio.Intent, exclude []string, trace *stationSelectionTrace) (radio.Station, []string, bool) {
	recent := m.StationVariety.recent()
	heard := make(map[string]bool)
	if m.StationVariety.Bias == 2 {
		for _, tune := range m.StationHistory.Tunes {
			heard[tune.StationID] = true
		}
		if m.ObservationHistory != nil {
			for _, event := range m.ObservationHistory.StationOutcomes() {
				if event.Kind == observation.StationTuneConfirmed {
					heard[event.StationID] = true
				}
			}
		}
	}
	var preferences stationPreferences
	var constraints stationRotationConstraints
	if path, err := appConfigPath("station-rotation-constraints.json"); err == nil {
		constraints, _ = readOptionalJSON[stationRotationConstraints](path)
	}
	appliedConstraints := false
	draw := m.StationRandom
	if draw == nil {
		draw = rand.IntN
	}
	options := radio.ChooseOptions{
		AllowCurrent: m.CurrentStationID == "", RecentLimit: recent, ExcludeIDs: exclude,
		Chooser: func(candidates []radio.Station) (radio.Station, bool) {
			if preferences.qualified == nil {
				var listens []observation.RadioTrackListen
				if m.ObservationHistory != nil {
					listens = m.ObservationHistory.RadioListens()
				}
				preferences = buildStationPreferences(listens, m.Favorites)
				preferences.reduced = m.ReducedStations
			}
			eligible := constrainedRotationCandidates(candidates, m.StationHistory.Tunes, constraints)
			appliedConstraints = len(eligible) < len(candidates)
			if trace != nil {
				for _, candidate := range candidates {
					trace.constrained[candidate.ID] = true
				}
			}
			return weightedStation(eligible, func(station radio.Station) int {
				weight, _ := preferences.weight(station)
				bonus, _ := m.StationVariety.boost(station, preferences, heard)
				if trace != nil {
					trace.weights[station.ID] = weight + bonus
					delete(trace.constrained, station.ID)
				}
				return weight + bonus
			}, draw)
		},
	}
	var cooling []string
	for _, warning := range m.stationHealthWarnings() {
		if warning.CoolingDown(time.Now()) {
			cooling = append(cooling, warning.StationID)
		}
	}
	options.ExcludeIDs = append(slices.Clone(exclude), cooling...)
	station, limit, ok := radio.ChooseWithRecency(intent.Criteria, m.StationHistory, options)
	bypassed := ok && len(cooling) > 0
	if !ok && len(cooling) > 0 {
		options.ExcludeIDs = exclude
		station, limit, ok = radio.ChooseWithRecency(intent.Criteria, m.StationHistory, options)
	}
	if trace != nil {
		trace.cooling, trace.recency = cooling, limit
	}
	if !ok {
		return radio.Station{}, nil, false
	}
	reasons := matchedCriteria(intent, station)
	if appliedConstraints {
		reasons = append(reasons, "Session rotation constraints limited recent or related choices.")
	}
	if bypassed {
		reasons = append(reasons, "Stations with recent repeated tune failures were deferred.")
	}
	if slices.Contains(cooling, station.ID) {
		reasons = append(reasons, "No other eligible station was available during the cooldown.")
	}
	switch {
	case recent == 0:
		reasons = append(reasons, "The recent-station repeat window is off.")
	case m.StationHistory.ContainsRecent(station.ID, recent):
		reasons = append(reasons, fmt.Sprintf("Eligible choices required relaxing the recent-station window to %d.", limit))
	case len(m.StationHistory.Tunes) > 0:
		reasons = append(reasons, fmt.Sprintf("This station was outside the last %d station visits.", recent))
	default:
		reasons = append(reasons, "There were no recent station visits to skip.")
	}
	_, boosts := preferences.weight(station)
	if _, reason := m.StationVariety.boost(station, preferences, heard); reason != "" {
		boosts = append(boosts, reason)
	}
	if len(boosts) == 0 {
		boosts = append(boosts, "This station had the base selection weight.")
	}
	return station, append(reasons, boosts...), true
}

func matchedCriteria(intent radio.Intent, station radio.Station) []string {
	reasons := []string{"Programmed intent  " + intent.Name}
	for _, facet := range []struct {
		name    string
		options []string
		values  []string
	}{
		{"Genre", intent.Criteria.Genres, []string{station.Genre}},
		{"Tags", intent.Criteria.Tags, station.Tags},
		{"Moods", intent.Criteria.Moods, station.Moods},
		{"Contexts", intent.Criteria.Contexts, station.Contexts},
	} {
		var matches []string
		for _, value := range facet.values {
			if slices.ContainsFunc(facet.options, func(option string) bool { return strings.EqualFold(option, value) }) {
				matches = append(matches, value)
			}
		}
		if len(matches) > 0 {
			reasons = append(reasons, facet.name+" matched  "+strings.Join(matches, ", "))
		}
	}
	if intent.Criteria.MinEnergy > 0 || intent.Criteria.MaxEnergy > 0 {
		low, high := max(1, intent.Criteria.MinEnergy), intent.Criteria.MaxEnergy
		if high == 0 {
			high = 5
		}
		reasons = append(reasons, fmt.Sprintf("Energy %d/5 within requested %d–%d.", station.Energy, low, high))
	}
	return reasons
}

func (m model) tuneWithReasons(station radio.Station, reasons []string) model {
	next, loaded := m.loadStation(station)
	if loaded {
		next.StationReasons = reasons
	}
	return next
}

func (m model) renderStationReasons() string {
	var rows []string
	if station, ok := m.CurrentStation(); ok {
		rows = append(rows, station.Name)
		if m.ReducedStations.Contains(station.ID) {
			rows = append(rows, "Less like this is on. Automatic selection gives this station less weight.")
		}
	} else if station, ok := radio.Find(m.PendingStationID); ok {
		rows = append(rows, "Tuning "+station.Name)
	}
	if len(rows) == 0 {
		rows = append(rows, "No radio station is playing or tuning.")
	} else if len(m.StationReasons) == 0 {
		rows = append(rows, "This station was tuned directly.")
	} else {
		rows = append(rows, m.StationReasons...)
	}
	offset := min(m.StationReasonsOffset, max(0, len(rows)-m.infoListRows()))
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	offset = min(offset, max(0, len(rows)-m.infoListRows()))
	return ui.RenderWrappedControls("WHY THIS STATION?", rows[offset:min(len(rows), offset+m.infoListRows())], m.Width, "l toggle less like this • ↑/↓ scroll • esc back")
}

func (m model) toggleStationFeedback(id string) model {
	if id == "" {
		return m
	}
	if m.ReducedStations == nil {
		m.PlaybackStatus = "Station feedback is unavailable."
	} else if err := m.ReducedStations.Toggle(id); err != nil {
		m.PlaybackStatus = err.Error()
	} else if m.ReducedStations.Contains(id) {
		m.PlaybackStatus = "Less like this saved."
	} else {
		m.PlaybackStatus = "Normal station preference restored."
	}
	return m
}
