package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/youtube"
)

func (m model) loadStation(station radio.Station) (model, bool) {
	m = m.checkpointMedia(m.LastPlayback, time.Now(), true)
	requested := time.Now()
	m = m.notePlaybackIncident(requested, incidentStationRequest, time.Time{})
	endpoints := station.Endpoints(m.StreamPreference)
	if m.StreamPreference == (radio.StreamPreference{}) && m.ProgrammingControls.Policy == 0 {
		if path, err := appConfigPath("station-endpoint-recovery.json"); err == nil {
			prefs, _ := readOptionalJSON[map[string]endpointRecoveryPreference](path)
			endpoints = preferredRecoveryEndpoints(station.ID, endpoints, "", prefs[station.ID].Enabled,
				m.ObservationHistory.RecentEndpointOutcomes(station.ID), requested)
		}
	}
	next, started := m.tryStationEndpoints(station.ID, endpoints, false)
	if !started {
		return next.notePlaybackIncident(time.Now(), incidentFailed, time.Time{}), false
	}

	m = next.clearLoadedPlayback().clearRadioInterlude()
	m.PendingEntryID = next.PendingEntryID
	m.PendingStationID = station.ID
	m.StationEndpoint = next.StationEndpoint
	m.StationEndpoints = next.StationEndpoints
	m.PendingSince = requested
	m.observeStation(observation.StationTuneRequested, station.ID)
	m.PlaybackStatus = "Tuning " + station.Name + "…"
	m = m.applyMediaSpeed(source.MediaItem{}).applyAudioLeveling(source.MediaItem{}, true)
	return m, true
}

func (m model) mediaPlaybackAddress(item source.MediaItem) (string, error) {
	if !item.Valid() || (item.Kind != source.MediaVideo && item.Kind != source.MediaTrack && item.Kind != source.MediaEpisode && item.Kind != source.MediaAudiobook) {
		return "", fmt.Errorf("choose a playable track or video")
	}
	if item.Ref.Source.Kind == source.KindJellyfin {
		return m.jellyfinFor(item).StreamTarget(item)
	}
	if item.Ref.Source.Kind == source.KindNavidrome {
		return m.navidromeFor(item).PlaybackURL(item)
	}
	if item.Ref.Source.Kind == source.KindLocal {
		return m.localPlaybackPath(item)
	}
	if path, _ := localPodcastEpisode(item); path != "" {
		return path, nil
	}
	_, err := remote.URL(item.Ref.URI, nil)
	return item.Ref.URI, err
}

func (m model) loadSourceMedia(item source.MediaItem) (model, bool) {
	return m.loadSourceMediaForSet(item, false, false, false)
}

func (m model) loadSourceMediaForQueue(item source.MediaItem, suspendSet bool) (model, bool) {
	return m.loadSourceMediaForSet(item, suspendSet, false, true)
}

func (m model) loadSourceMediaForSet(item source.MediaItem, suspendSet, keepSet, keepInterlude bool) (model, bool) {
	address, err := m.mediaPlaybackAddress(item)
	if err != nil {
		m.PlaybackStatus = safeDiagnostic(err.Error())
		return m.notePlaybackIncidentFor(time.Now(), incidentForFailure(classifyMediaFailure(err.Error())), time.Time{}, item.Ref.Source.Kind), false
	}
	if m.Player == nil {
		m.PlaybackStatus = "Playback is unavailable."
		return m, false
	}
	m = m.checkpointMedia(m.LastPlayback, time.Now(), true)
	local := item.Ref.Source.Kind == source.KindLocal || item.Ref.Source.Kind == source.KindPodcast && filepath.IsAbs(address)
	if item.Ref.Source.Kind == source.KindJellyfin || item.Ref.Source.Kind == source.KindPodcast && !local {
		if item.Ref.Source.Kind == source.KindJellyfin {
			address, err = m.jellyfinFor(item).PlaybackURL(item)
		} else {
			address, err = m.PodcastRelay.Address(address, item.Ref.Source.URI)
		}
		if err != nil {
			m.PlaybackStatus = safeDiagnostic(err.Error())
			return m.notePlaybackIncidentFor(time.Now(), incidentForFailure(classifyMediaFailure(err.Error())), time.Time{}, item.Ref.Source.Kind), false
		}
	}
	requested := time.Now()
	m = m.notePlaybackIncidentFor(requested, incidentMediaRequest, time.Time{}, item.Ref.Source.Kind)
	var id int64
	if item.Ref.Source.Kind == source.KindLocal {
		id, err = m.Player.Load(address)
	} else {
		_, youtubeURL := youtube.ParseURL(address)
		id, err = m.Player.LoadRemote(address, item.Ref.Source.Kind == source.KindYouTube && youtubeURL)
	}
	if err != nil {
		m.PlaybackStatus = safeDiagnostic(err.Error())
		return m.notePlaybackIncidentFor(time.Now(), incidentForFailure(classifyMediaFailure(err.Error())), requested, item.Ref.Source.Kind), false
	}

	m = m.clearLoadedPlayback()
	if !keepInterlude {
		m = m.clearRadioInterlude()
	}
	m.PendingEntryID = id
	m.PendingMedia = item
	m.SpokenItemPreference = preferenceForMedia(item)
	if !keepSet {
		if suspendSet {
			m = m.clearDJSetProgress()
		} else {
			m = m.cancelActiveDJSet()
		}
		m.DJSet = djSet{}
		m.ActiveIntent = radio.Intent{}
		m.MixedStage = mixedSetStage{}
	}
	m.PendingSince = requested
	m.FailedStationIDs = nil
	m.PlaybackStatus = "Opening " + item.Ref.Name + "…"
	m = m.applyMediaSpeed(item).applyAudioLeveling(item, false)
	return m, true
}

func (m model) clearLoadedPlayback() model {
	m.PlaybackGeneration++
	if m.Transcript.Cancel != nil {
		m.Transcript.Cancel()
	}
	m.Transcript = transcriptView{Request: m.Transcript.Request + 1}
	if m.Chapters.Cancel != nil {
		m.Chapters.Cancel()
	}
	m.Chapters = chapterView{Request: m.Chapters.Request + 1}
	m = m.clearTrackState()
	m.PlaybackItem = metadata.PlaybackItem{}
	m.OnAir = false
	m.DJNote = ""
	m.DJNoteForTrack = false
	m.resetRadioListening()
	m.CurrentStationID = ""
	m.SourceMedia = source.MediaItem{}
	m.PlayingBook = audiobookParts{}
	m.SpokenItemPreference = spokenPreference{}
	m.SpokenOutroSkipped = false
	m.ExcerptRoot, m.ExcerptEnd = 0, 0
	m.SavedTrackPlayback = nil
	m.FiniteMediaRetried = false
	m.PlayingFromQueue = false
	m.PendingMediaOffset = 0
	m.MediaProgressAt = time.Time{}
	m.MediaProgressStarted = false
	m.PlayingEntryID = 0
	m.MediaIdleSince = time.Time{}
	m.LastStationConfirmedAt = time.Time{}
	m.StationRotation = stationRotation{}
	m.PendingNavigation = nil
	m.PendingEnergy = 0
	m.StationEndpoints = nil
	m.StationReasons = nil
	m.StationEndpoint = ""
	m.StationIdleSince = time.Time{}
	m.RecoveringStation = false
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
		m.StationIdleSince = time.Time{}
		return m, false
	}
	if next, ended := m.reconcileMediaEnd(snapshot); ended {
		return next, false
	}
	if m.PendingEntryID != 0 {
		if snapshot.RootID == m.PendingEntryID && !snapshot.IsIdle && snapshot.Path != "" {
			phase := incidentConfirm
			since := m.PendingSince
			if m.RecoveringStation {
				phase, since = incidentRecovered, m.RecoveryStarted
			}
			m = m.notePlaybackIncident(now, phase, since)
			m.PlayingEntryID = m.PendingEntryID
			m.CurrentStationID = m.PendingStationID
			m.SourceMedia = m.PendingMedia
			m.PlaybackStatus = ""
			if m.CurrentStationID != "" {
				m = m.recordEndpoint(m.CurrentStationID, m.StationEndpoint, "playing").recordSetVisit()
				if !m.RecoveringStation {
					if m.PendingNavigation != nil {
						m.StationHistory = *m.PendingNavigation
					}
					m.LastStationConfirmedAt = now
					m.StationHistory.Add(m.CurrentStationID, now)
					m.ConfirmedRadioID = m.CurrentStationID
					m.noteStationReturn(m.CurrentStationID, now)
					m.observeStation(observation.StationTuneConfirmed, m.CurrentStationID)
				} else {
					m.ConfirmedRadioID = m.CurrentStationID
					m.LastStationConfirmedAt = now
				}
			} else {
				if m.SourceMedia.Ref.Source.Kind == source.KindLocal {
					m.SourceMedia.Artist, m.SourceMedia.Title = localTrackInfo(m.SourceMedia, snapshot)
				}
				m.confirmMedia(m.SourceMedia)
				offset := m.PendingMediaOffset
				if offset == 0 && m.ExcerptRoot == 0 {
					offset = m.spokenIntro(snapshot.Duration)
				}
				if offset > 0 && m.Player != nil {
					if err := m.Player.Seek(offset, true); err != nil {
						m.PlaybackStatus = "Resume: " + err.Error()
					}
					m.MediaProgressAt = now
				}
				m.PendingMediaOffset = 0
			}
			m.PendingEntryID = 0
			m.RecoveringStation = false
			m.PendingNavigation = nil
			m.PendingStationID = ""
			m.PendingMedia = source.MediaItem{}
			m.PendingSince = time.Time{}
			if energy := m.PendingEnergy; energy > 0 {
				m.ActiveIntent.Criteria.MinEnergy = energy
				m.ActiveIntent.Criteria.MaxEnergy = energy
				m.PlaybackStatus = fmt.Sprintf("Session intensity set to %d/5.", energy)
				m.PendingEnergy = 0
			}
			m = m.rememberProgrammedSession()
		} else if snapshot.Paused {
			m.PendingSince = now
		} else if now.Sub(m.PendingSince) >= stationTuneGracePeriod {
			m = m.notePlaybackIncident(now, incidentTimeout, m.PendingSince)
			failed := m.PendingStationID
			if failed != "" {
				m = m.recordEndpoint(failed, m.StationEndpoint, m.endpointPhase()+" timeout")
				if next, started := m.tryStationEndpoints(failed, m.StationEndpoints, m.RecoveringStation); started {
					next.PendingSince = time.Now()
					next = next.notePlaybackIncident(next.PendingSince, incidentFallback, time.Time{})
					next.PlaybackStatus = "Trying backup for " + failed + "…"
					return next, false
				} else {
					m = next
				}
			}
			if m.PendingMedia.Valid() {
				if next, retried := m.retryFiniteMedia(m.PendingMedia, m.sourceMediaFailure(m.PendingMedia, failureTransport), now); retried {
					return next, false
				}
			}
			if m.PendingMedia.Valid() && m.PlayingFromQueue {
				if !m.recordFailedQueuePlayback(m.PendingMedia, "Timed out waiting for playback.") {
					m.PendingSince = now
					return m, false
				}
			}
			if m.MixedStage.Active && m.PendingMedia.Valid() {
				next, _ := m.clearLoadedPlayback().playNextMixedStageItem(now)
				return next, false
			}
			next := m.stationPlaybackFailed(failed, m.RecoveringStation)
			if m.SavedTrackPlayback != nil {
				return next.offerSavedAlternatesAt(m.SavedTrackPlayback, m.PendingMediaOffset), false
			}
			if m.PendingMedia.Valid() && (len(next.MediaQueue) > 0 || m.PlayingFromQueue) {
				next = next.playNextQueuedMedia()
			}
			return next, false
		}
	}
	if m.PlayingEntryID != 0 && m.CurrentStationID != "" && snapshot.IsIdle &&
		!snapshot.Paused && (snapshot.RootID == 0 || snapshot.RootID == m.PlayingEntryID) {
		m.RadioListening.Interrupt()
		if m.StationIdleSince.IsZero() {
			m.StationIdleSince = now
		}
		if now.Sub(m.StationIdleSince) < stationDropGracePeriod {
			return m, false
		}
		id := m.CurrentStationID
		m = m.recordEndpoint(id, m.StationEndpoint, "interrupted after playback started")
		endpoints, reasons := m.StationEndpoints, m.StationReasons
		switch m.ProgrammingControls.Policy {
		case 1:
			endpoints = nil
		case 2:
			return m.stationPlaybackFailed(id, true), false
		}
		if _, known := radio.Find(id); known && len(endpoints) == 0 && m.StationEndpoint != "" && now.Sub(m.LastStationRetry) >= time.Minute {
			endpoints = []string{m.StationEndpoint}
			m.LastStationRetry = now
		}
		m = m.notePlaybackIncident(now, incidentRecovery, m.StationIdleSince).clearLoadedPlayback()
		m.RecoveryStarted = now
		if next, started := m.tryStationEndpoints(id, endpoints, true); started {
			next.PendingStationID = id
			next.PendingSince = now
			next.RecoveringStation = true
			next.StationReasons = reasons
			next.PlaybackStatus = "Reconnecting to " + id + "…"
			return next, false
		} else {
			return next.stationPlaybackFailed(id, true), false
		}
	}
	m.StationIdleSince = time.Time{}
	if m.CurrentStationID != "" && snapshot.Paused && snapshot.RootID == 0 {
		m.RadioListening.Interrupt()
		return m, false
	}
	if m.SourceMedia.Valid() && len(m.MediaQueue) > 0 && snapshot.RootID == 0 && snapshot.IsIdle {
		// An idle property sample may arrive before the matching end-file event.
		if m.MediaIdleSince.IsZero() {
			m.MediaIdleSince = now
		}
		if now.Sub(m.MediaIdleSince) < stationDropGracePeriod {
			return m, false
		}
	} else {
		m.MediaIdleSince = time.Time{}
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

const stationDropGracePeriod = 4 * time.Second

func (m model) endpointPhase() string {
	if m.RecoveringStation {
		return "recovery"
	}
	return "startup"
}

func (m model) tryStationEndpoints(stationID string, endpoints []string, recovering bool) (model, bool) {
	if m.Player == nil {
		return m, false
	}
	if m.ProgrammingControls.Policy == 2 {
		if m.PendingEntryID != 0 && m.PendingStationID == stationID {
			return m, false
		}
		endpoints = endpoints[:min(1, len(endpoints))]
	}
	phase := "startup"
	if recovering {
		phase = "recovery"
	}
	for i, address := range endpoints {
		if i > 0 {
			m = m.notePlaybackIncident(time.Now(), incidentFallback, time.Time{})
		}
		if _, err := remote.URL(address, nil); err != nil {
			m = m.recordEndpoint(stationID, address, phase+" invalid URL")
			m.PlaybackStatus = safeDiagnostic(err.Error())
			continue
		}
		playbackAddress := address
		var err error
		if m.DirectRadioRelay {
			playbackAddress, err = m.RadioRelay.DirectRadioAddress(address)
		}
		var id int64
		if err == nil {
			id, err = m.Player.LoadRemote(playbackAddress, false)
		}
		if err != nil {
			m = m.recordEndpoint(stationID, address, phase+" load failed: "+safeDiagnostic(err.Error()))
			m.PlaybackStatus = safeDiagnostic(err.Error())
			continue
		}
		m.PendingEntryID = id
		m.StationEndpoint = address
		m.StationEndpoints = endpoints[i+1:]
		m = m.recordEndpoint(stationID, address, phase+" requested")
		return m, true
	}
	return m, false
}

func (m model) stationPlaybackFailed(stationID string, interrupted bool) model {
	since := m.PendingSince
	if interrupted {
		since = m.RecoveryStarted
	}
	m = m.notePlaybackIncident(time.Now(), incidentFailed, since).clearLoadedPlayback()
	m.PlaybackStatus = "Playback did not start."
	if interrupted {
		m.PlaybackStatus = "Station dropped and recovery ran out of endpoints."
	}
	if stationID != "" {
		if !interrupted {
			m.observeStation(observation.StationTuneFailed, stationID)
		}
		m = m.failStation(stationID)
		if m.ActiveIntent.Active() && m.Player != nil && m.ProgrammingControls.Policy == 0 {
			m = m.nextStation()
		}
	}
	if m.PendingEntryID == 0 && m.Player != nil {
		if err := m.Player.Stop(); err != nil {
			m.PlaybackStatus += " " + err.Error()
		}
	}
	return m
}

func (m model) recordEndpoint(id, address, status string) model {
	now := time.Now()
	var startup time.Duration
	if status == "playing" && !m.PendingSince.IsZero() {
		startup = now.Sub(m.PendingSince)
	}
	if address != "" {
		if m.ObservationHistory != nil && !strings.HasSuffix(status, " requested") {
			m.ObservationHistory.RecordEndpoint(observation.EndpointOutcome{StationID: id, Address: address, Status: status, At: now, Startup: startup, Recovered: status == "playing" && m.RecoveringStation})
		}
		const limit = 12
		events := m.EndpointEvents
		m.EndpointEvents = append([]string{fmt.Sprintf("Endpoint %s  %s  %s", id, status, address)}, events[:min(len(events), limit-1)]...)
	}
	return m
}
