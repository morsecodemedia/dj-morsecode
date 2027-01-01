package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func (m model) applyControlAction(
	action controls.Action,
) (tea.Model, tea.Cmd) {

	switch action {

	case controls.ActionQuit:

		return m.checkpointMedia(m.LastPlayback, time.Now(), true), tea.Quit

	case controls.ActionSeekBack:
		return m.seekMedia(m.spokenSeek(-15 * time.Second)), nil
	case controls.ActionSeekForward:
		return m.seekMedia(m.spokenSeek(30 * time.Second)), nil
	case controls.ActionCancel:

		if m.CommandMode ==
			controls.ModeVolume {

			m = m.enterCommandMode(
				controls.ModeControls,
			)

			return m, nil
		}

		m = m.leaveCommandMode()

		return m, nil

	case controls.ActionEnterControls:

		m = m.enterCommandMode(
			controls.ModeControls,
		)

		return m, nil

	case controls.ActionEnterTune:

		m = m.enterCommandMode(
			controls.ModeTune,
		)

		return m, nil

	case controls.ActionEnterEnhancements:

		m = m.enterCommandMode(
			controls.ModeEnhancements,
		)

		return m, nil

	case controls.ActionEnterInfo:

		m = m.enterCommandMode(
			controls.ModeInfo,
		)

		return m, nil

	case controls.ActionEnterVolume:

		m = m.enterCommandMode(
			controls.ModeVolume,
		)

		return m, nil

	case controls.ActionStationCollections:
		return m.openStationCollections(), nil
	case controls.ActionOpenStations, controls.ActionOpenFavoriteStations, controls.ActionOpenHiddenStations, controls.ActionOpenSpokenStations:

		m = m.leaveCommandMode()
		m.StationPickerOpen = true
		m.StationSearch = ""
		m.EditingStationSearch = false
		m.FavoriteStationsOnly = action == controls.ActionOpenFavoriteStations
		m.HiddenStationsOnly = action == controls.ActionOpenHiddenStations
		m.SpokenStationsOnly = action == controls.ActionOpenSpokenStations
		m.StationIndex = 0

		return m, nil

	case controls.ActionOpenGenres:

		m = m.leaveCommandMode()
		m.GenrePickerOpen = true
		m.GenreIndex = 0

		return m, nil

	case controls.ActionOpenMoods:

		m = m.leaveCommandMode()
		m.MoodPickerOpen = true
		m.MoodIndex = 0

		return m, nil

	case controls.ActionOpenVibes:

		m = m.leaveCommandMode()
		m.VibePickerOpen = true
		m.VibeIndex = 0

		return m, nil

	case controls.ActionResumeEpisode:
		next, _ := m.resumeMedia(m.unfinishedEpisode())
		return next, nil
	case controls.ActionResumeDJSet:
		return m.resumeDJSet(time.Now()), nil
	case controls.ActionDJSet:
		m = m.leaveCommandMode()
		m.DJSet.Open = true
		return m, nil
	case controls.ActionSearchSources:
		return m.openDiscovery(), nil
	case controls.ActionDiscoveryRecap:
		return m.openDiscoveryRecap(time.Now()), nil
	case controls.ActionImportStationFeed:
		return m.openStationFeedImport(), nil
	case controls.ActionStationDirectory:
		return m.openStationDirectory(), nil
	case controls.ActionProviderDiagnostics:
		return m.checkProviders()
	case controls.ActionResumeRadioInterlude:
		return m.resumeRadioInterlude(), nil
	case controls.ActionContinueListening:
		return m.openContinueListening(), nil
	case controls.ActionOpenPodcasts:
		return m.openPodcasts()
	case controls.ActionDJNoteLibrary:
		return m.openDJNoteLibrary(), nil
	case controls.ActionSavedMoments:
		return m.openSavedMoments(), nil
	case controls.ActionOpenMediaBookmarks:
		return m.openMediaBookmarks(m.SourceMedia), nil
	case controls.ActionOpenChapters:
		return m.openChapters()
	case controls.ActionSpokenSpeed:
		return m.cycleSpokenSpeed(), nil
	case controls.ActionOpenTranscript:
		return m.openTranscript()
	case controls.ActionOpenNavidrome:
		return m.openRemoteMusic(source.KindNavidrome)
	case controls.ActionOpenJellyfin:
		return m.openRemoteMusic(source.KindJellyfin)
	case controls.ActionOpenLocalMusic:
		return m.openLocalLibrary()

	case controls.ActionOpenMediaQueue:
		m.refreshMediaQueue()
		m.MediaQueueOpen = true
		m.MediaQueueIndex = 0
		return m.leaveCommandMode(), nil

	case controls.ActionOpenYouTube:

		m = m.leaveCommandMode()
		m.YouTubePickerOpen = true
		m.YouTubeIndex = 0

		return m, nil

	case controls.ActionOpenObservations:

		m = m.leaveCommandMode()
		m.ObservationHistoryOpen = true

		return m, nil

	case controls.ActionOpenHistory:

		m = m.leaveCommandMode()
		m.ListeningHistoryOpen = true
		m.ListeningHistoryFilter = 0
		m.HistorySearch = historySearch{}
		m.HistorySearchOpen = false
		m.ListeningHistoryOffset = 0

		return m, nil

	case controls.ActionOpenListeningTrends:
		m.TrendsOpen = true
		m.TrendsOffset = 0
		return m.leaveCommandMode(), nil

	case controls.ActionTrackBrowserSearch:
		return m.openTrackBrowserSearch(m.Song.Artist, m.Song.Title), nil
	case controls.ActionOpenMusicLinks:
		return m.openMusicLinks(), nil

	case controls.ActionOpenSavedTracks:
		m.SavedTracksOpen = true
		m.SavedTracksIndex = 0
		m.PlaybackStatus = ""
		return m.leaveCommandMode(), nil

	case controls.ActionSaveTrack:
		return m.leaveCommandMode().saveTrack(m.Song.Artist, m.Song.Title, m.SourceMedia), nil

	case controls.ActionStationReasons:
		m.StationReasonsOpen = true
		m.StationReasonsOffset = 0
		return m.leaveCommandMode(), nil

	case controls.ActionSessionSummaries:
		m = m.leaveCommandMode()
		m.SessionSummariesOpen = true
		m.SessionSummariesOffset = 0
		return m, nil

	case controls.ActionPlaybackInspector:
		m = m.leaveCommandMode()
		m.PlaybackInspectorOpen = true
		m.PlaybackInspectorOffset = 0
		return m, nil

	case controls.ActionOpenStationHealth:
		m = m.leaveCommandMode()
		m.StationHealthOpen = true
		m.HealthSearch = ""
		m.EndpointHealthOpen, m.UnobservedHealthOnly = false, false
		m.StationHealthIndex = 0
		return m, nil

	case controls.ActionTrackDetails:
		m = m.leaveCommandMode()
		m.TrackDetailsOpen = true
		m.TrackDetailsOffset = 0
		return m, nil

	case controls.ActionRelatedTracks:
		return m.leaveCommandMode().openRelatedTracks(m.Song.Artist, m.Song.Title)

	case controls.ActionFollowMode:
		m.FollowMode = !m.FollowMode
		return m.leaveCommandMode(), nil

	case controls.ActionOpenShowCalendar:
		return m.openShowCalendar()
	case controls.ActionToggleASCIIVisualizer:
		if m.ASCIIVisualizer != nil {
			return m.closeASCIIVisualizer(), nil
		}
		return m.openASCIIVisualizer()
	case controls.ActionToggleLyrics:

		m.LyricsVisible =
			!m.LyricsVisible

		m = m.leaveCommandMode()

		return m, nil
	case controls.ActionBack:

		if m.StationHistory.CanBack() {

			history := m.StationHistory
			tune, ok := history.Back()

			if !ok {
				return m, nil
			}

			m = m.tuneHistory(tune, history)

			m = m.leaveCommandMode()

			return m, nil
		}

		m = m.previousStation()
		m = m.leaveCommandMode()

		return m, nil

	case controls.ActionResumeSession:
		return m.startIntent(m.SavedSession.Intent, m.SavedSession.StationID), nil

	case controls.ActionOpenPinnedIntents:
		m.PinnedPickerOpen = true
		m.PinnedIndex = 0
		return m.leaveCommandMode(), nil

	case controls.ActionKeepCookin:
		m = m.leaveCommandMode()
		if !m.ActiveIntent.Active() || m.CurrentStationID == "" {
			m.PlaybackStatus = "Start a vibe, mood, or genre to use Keep Cookin’."
			return m, nil
		}
		station, reasons, ok := m.programmedStation()
		if !ok {
			m.PlaybackStatus = "No other available station fits this session."
			return m, nil
		}
		return m.tuneWithReasons(station, reasons), nil

	case controls.ActionNext:

		if m.StationHistory.CanForward() {

			history := m.StationHistory
			tune, ok := history.Forward()

			if !ok {
				return m, nil
			}

			m = m.tuneHistory(tune, history)

			m = m.leaveCommandMode()

			return m, nil
		}

		m = m.nextStation()
		m = m.leaveCommandMode()

		return m, nil

	case controls.ActionHideCurrentStation:
		m = m.leaveCommandMode()
		if station, ok := m.CurrentStation(); ok {
			m = m.toggleHiddenStation(*station)
		} else {
			m.PlaybackStatus = "Tune a station to hide it."
		}
		return m, nil

	case controls.ActionEncore, controls.ActionSurpriseMe, controls.ActionGoDeeper:
		return m.exploreStation(action), nil

	case controls.ActionTakeMeSideways:
		m = m.leaveCommandMode()
		current, found := m.CurrentStation()
		if !found || !m.ActiveIntent.Active() {
			m.PlaybackStatus = "Start a vibe, mood, or genre to take a sideways turn."
			return m, nil
		}
		excluded := m.automaticExclusions()
		if m.ActiveIntent.Type == radio.IntentCollection || m.DJSet.active() && m.DJSet.Custom[m.DJSet.Phase].Minutes > 0 {
			for _, station := range radio.Stations {
				if !m.activeStationCriteria().Matches(station) {
					excluded = append(excluded, station.ID)
				}
			}
		}
		station, ok := radio.ChooseSideways(*current, m.StationHistory, radio.ChooseOptions{
			RecentLimit: m.StationVariety.recent(), Chooser: radio.RandomCandidate, ExcludeIDs: excluded,
		})
		if !ok {
			m.PlaybackStatus = "No available station in a different genre at similar energy."
			return m, nil
		}
		return m.tuneWithReasons(station, []string{"Take Me Sideways chose a different genre at similar energy."}), nil

	case controls.ActionCoolItDown, controls.ActionGoHarder:
		m = m.leaveCommandMode()
		direction := radio.LowerEnergy
		unavailable := "No lower-energy station fits this session."
		if action == controls.ActionGoHarder {
			direction = radio.HigherEnergy
			unavailable = "No higher-energy station fits this session."
		}
		current, found := m.CurrentStation()
		if !found || !m.ActiveIntent.Active() {
			m.PlaybackStatus = "Start a vibe, mood, or genre to change session intensity."
			return m, nil
		}
		if current.Energy == 0 {
			m.PlaybackStatus = "The current station has no energy rating."
			return m, nil
		}
		station, ok := radio.ChooseIntensity(*current, m.activeStationCriteria(), direction, m.StationHistory, radio.ChooseOptions{
			RecentLimit: m.StationVariety.recent(), Chooser: radio.RandomCandidate, ExcludeIDs: m.automaticExclusions(),
		})
		if !ok {
			m.PlaybackStatus = unavailable
			return m, nil
		}
		next, loaded := m.loadStation(station)
		if loaded {
			next.PendingEnergy = station.Energy
			intent := m.ActiveIntent
			intent.Criteria.MinEnergy, intent.Criteria.MaxEnergy = station.Energy, station.Energy
			next.StationReasons = matchedCriteria(intent, station)
		}
		return next, nil

	case controls.ActionStopPlayback:
		m.ProgrammingControls = programmingControls{}
		m = m.leaveCommandMode().clearRadioInterlude()
		if err := m.Player.Stop(); err != nil {
			m.PlaybackStatus = err.Error()
			return m, nil
		}
		m = m.checkpointMedia(m.LastPlayback, time.Now(), true)
		m = m.clearLoadedPlayback().cancelDJSetFor("Stopped by listener.")
		m.LastPlayback = playbackSnapshot{IsIdle: true}
		m.ActiveIntent = radio.Intent{}
		m.FailedStationIDs = nil
		return m, nil

	case controls.ActionTogglePause:
		m.PlaybackGeneration++

		paused := m.Player.Paused()

		if err := m.Player.SetPaused(
			!paused,
		); err != nil {

			return m, nil
		}
		m.RadioListening.Interrupt()

		return m, nil

	case controls.ActionToggleMute:
		m.PlaybackGeneration++

		muted := m.Player.Muted()

		if err := m.Player.SetMuted(
			!muted,
		); err != nil {

			return m, nil
		}
		m.RadioListening.Interrupt()

		return m, nil

	case controls.ActionVolumeUp:
		m.PlaybackGeneration++

		previousVolume := m.Player.Volume()
		volume := previousVolume + 5

		if volume > 100 {
			volume = 100
		}

		if err := m.Player.SetVolume(
			volume,
		); err != nil {

			return m, nil
		}

		if previousVolume == 0 {
			m.RadioListening.Interrupt()
		}
		return m, nil

	case controls.ActionVolumeDown:
		m.PlaybackGeneration++

		volume :=
			m.Player.Volume() - 5

		if volume < 0 {
			volume = 0
		}

		if err := m.Player.SetVolume(
			volume,
		); err != nil {

			return m, nil
		}

		if volume == 0 {
			m.RadioListening.Interrupt()
		}
		return m, nil

	}

	return m, nil

}
