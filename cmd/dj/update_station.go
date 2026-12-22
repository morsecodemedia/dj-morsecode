package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func (m model) loadStation(station radio.Station) (model, bool) {
	id, remaining, err := loadStationEndpoint(append([]string{station.StreamURL}, station.BackupURLs...), m.Player.Load)
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m, false
	}

	m = m.clearLoadedPlayback()
	m.PendingEntryID = id
	m.PendingStationID = station.ID
	m.PendingEndpoints = remaining
	m.PendingSince = time.Now()
	m.observeStation(observation.StationTuneRequested, station.ID)
	m.PlaybackStatus = "Tuning " + station.Name + "…"
	return m, true
}

func (m model) loadSourceMedia(item source.MediaItem) (model, bool) {
	id, err := m.Player.Load(item.Ref.URI)
	if err != nil {
		m.PlaybackStatus = err.Error()
		return m, false
	}

	m = m.clearLoadedPlayback()
	m.PendingEntryID = id
	m.PendingMedia = item
	m.PendingSince = time.Now()
	m.ActiveIntent = radio.Intent{}
	m.FailedStationIDs = nil
	m.PlaybackStatus = "Opening " + item.Ref.Name + "…"
	return m, true
}

func (m model) clearLoadedPlayback() model {
	m = m.clearTrackState()
	m.PlaybackItem = metadata.PlaybackItem{}
	m.OnAir = false
	m.EnrichmentMatch = metadata.EnrichmentMatch{}
	m.DJNote = ""
	m.resetRadioListening()
	m.CurrentStationID = ""
	m.SourceMedia = source.MediaItem{}
	m.PlayingEntryID = 0
	m.LastStationConfirmedAt = time.Time{}
	m.PendingNavigation = nil
	m.PendingEnergy = 0
	m.PendingEndpoints = nil
	m.PendingEntryID = 0
	m.PendingStationID = ""
	m.PendingMedia = source.MediaItem{}
	m.PendingSince = time.Time{}
	m.PlaybackStatus = ""
	return m
}

func (m model) reconcilePlayback(snapshot playbackSnapshot, now time.Time) (model, bool) {
	if !snapshot.Valid {
		m.RadioListening.Interrupt()
		return m, false
	}
	if m.PendingEntryID != 0 {
		if snapshot.RootID == m.PendingEntryID && !snapshot.IsIdle && snapshot.Path != "" {
			m.PlayingEntryID = m.PendingEntryID
			m.CurrentStationID = m.PendingStationID
			m.SourceMedia = m.PendingMedia
			if m.CurrentStationID != "" {
				if m.PendingNavigation != nil {
					m.StationHistory = *m.PendingNavigation
				}
				m.LastStationConfirmedAt = now
				m.StationHistory.Add(m.CurrentStationID, now)
				m.ConfirmedRadioID = m.CurrentStationID
				m.noteStationReturn(m.CurrentStationID, now)
				m.observeStation(observation.StationTuneConfirmed, m.CurrentStationID)
			} else {
				if m.ObservationService != nil {
					m.ObservationService.ResetMedia()
				}
				m.observeMedia(m.SourceMedia)
			}
			m.PendingEntryID = 0
			m.PendingEndpoints = nil
			m.PendingNavigation = nil
			m.PendingStationID = ""
			m.PendingMedia = source.MediaItem{}
			m.PendingSince = time.Time{}
			m.PlaybackStatus = ""
			if energy := m.PendingEnergy; energy > 0 {
				m.ActiveIntent.Criteria.MinEnergy = energy
				m.ActiveIntent.Criteria.MaxEnergy = energy
				m.PlaybackStatus = fmt.Sprintf("Session intensity set to %d/5.", energy)
				m.PendingEnergy = 0
			}
		} else if snapshot.Paused {
			m.PendingSince = now
		} else if now.Sub(m.PendingSince) >= stationTuneGracePeriod {
			if len(m.PendingEndpoints) > 0 && m.Player != nil {
				id, remaining, err := loadStationEndpoint(m.PendingEndpoints, m.Player.Load)
				if err == nil {
					m.PendingEntryID = id
					m.PendingEndpoints = remaining
					m.PendingSince = now
					m.PlaybackStatus = "Trying backup for " + m.PendingStationID + "…"
					return m, false
				}
			}
			failed := m.PendingStationID
			m = m.clearLoadedPlayback()
			m.PlaybackStatus = "Playback did not start."
			if failed != "" {
				m.observeStation(observation.StationTuneFailed, failed)
				m = m.failStation(failed)
				if m.ActiveIntent.Active() && m.Player != nil {
					m = m.nextStation()
				}
			}
			if m.PendingEntryID == 0 && m.Player != nil {
				if err := m.Player.Stop(); err != nil {
					m.PlaybackStatus = "Playback did not start. " + err.Error()
				}
			}
		}
	}
	if m.PlayingEntryID != 0 && snapshot.RootID != m.PlayingEntryID &&
		(snapshot.RootID != 0 || snapshot.IsIdle) {
		return m.clearLoadedPlayback(), false
	}
	if m.PlayingEntryID == 0 || snapshot.RootID != m.PlayingEntryID {
		m.RadioListening.Interrupt()
		return m, false
	}
	return m, true
}

func loadStationEndpoint(endpoints []string, load func(string) (int64, error)) (int64, []string, error) {
	lastErr := fmt.Errorf("no station endpoint available")
	for i, endpoint := range endpoints {
		id, err := load(endpoint)
		if err == nil {
			return id, endpoints[i+1:], nil
		}
		lastErr = err
	}
	return 0, nil, lastErr
}
