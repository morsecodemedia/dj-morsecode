package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func (m model) updateKey(
	msg tea.KeyMsg,
) (tea.Model, tea.Cmd) {

	key := msg.String()
	if m.CatalogMaintenance.Open {
		return m.updateCatalogMaintenance(key)
	}
	if m.ListeningReport.Open {
		return m.updateListeningReport(msg), nil
	}
	if m.RecordingConnections.Open {
		return m.updateRecordingConnections(key)
	}
	if m.AudiobookShelf.Open {
		return m.updateAudiobookShelf(key)
	}
	if m.TranscriptLibrary.Open {
		return m.updateTranscriptLibrary(msg)
	}
	if m.BatchRelink.Open {
		return m.updateBatchRelink(key), nil
	}
	if m.ProgrammingControls.Open {
		return m.updateProgrammingControls(msg)
	}
	if m.RotationPreview {
		switch key {
		case "esc":
			m.RotationPreview = false
		case "a":
			m.ProgrammingControls.Open, m.ProgrammingControls.Editing = true, true
			m.ProgrammingControls.Input = ""
		case "r":
			m.ProgrammingControls.Open = true
		}
		return m, nil
	}
	if m.DJSchedule.Open {
		return m.updateDJSchedule(key)
	}
	if m.ShowCalendar.Open {
		if m.ShowCalendar.Agenda != nil {
			return m.updateUnifiedCalendar(msg, time.Now())
		}
		return m.updateShowCalendar(key)
	}
	if m.AudiobookParts.Open {
		return m.updateAudiobookParts(key), nil
	}
	if m.LocalRelink.Open {
		return m.updateLocalRelink(key), nil
	}
	if m.QueuePreflight.Open {
		return m.updateQueuePreflight(key), nil
	}
	if m.FollowedRadioShows.Open {
		return m.updateFollowedRadioShows(key)
	}
	if m.ListeningProfiles.Open {
		return m.updateListeningProfiles(msg), nil
	}
	if m.VarietyOpen {
		return m.updateVariety(key), nil
	}
	if m.SmartQueues.Open {
		return m.updateSmartQueues(msg)
	}
	if m.ShowGuide.Open {
		return m.updateShowGuide(key)
	}
	if m.AudioLevelOpen {
		return m.updateAudioLeveling(key), nil
	}
	if m.HomeLayoutEditor.Open {
		return m.updateHomeLayout(key), nil
	}
	if m.Palette.Open {
		return m.updatePalette(msg)
	}
	if m.SleepTimer.Open {
		return m.updateSleepTimer(key, time.Now()), nil
	}
	if key == "ctrl+t" {
		m.SleepTimer.Open = true
		m.SleepTimer.Index = 0
		return m, nil
	}
	if m.StationCollections.Open {
		return m.updateStationCollections(msg), nil
	}
	if m.Editor.Catalog != nil {
		if m.Editor.Classification.Open || key == "r" && !m.Editor.Compare && !m.Editor.Review && m.Editor.Field == "" {
			return m.updateStationClassification(key)
		}
		if m.Editor.Compare {
			return m.updateEndpointComparison(key)
		}
		return m.updateStationEditor(msg), nil
	}
	if m.LocalLyric.Mode != "" {
		return m.updateLocalLyricImport(msg)
	}
	if m.PersonalNoteEditor.Step != "" {
		return m.updatePersonalDJNote(msg), nil
	}
	if m.NoteLibrary.Open {
		return m.updateDJNoteLibrary(msg), nil
	}
	if m.MusicLinks.Open {
		return m.updateMusicLinks(msg)
	}
	if m.ProviderDiagnostics.Open {
		return m.updateProviderDiagnostics(key)
	}
	if m.DJSetRecaps.Open {
		return m.updateSetRecaps(key), nil
	}
	if m.DJStageEditor.Open {
		return m.updateDJStageEditor(key), nil
	}
	if m.DJSet.Open {
		return m.updateDJSetView(msg), nil
	}
	if m.FeedImport.Open {
		return m.updateStationFeedImport(msg)
	}
	if m.Directory.Open {
		return m.updateDirectoryKey(msg)
	}
	if m.SavedMoments.Open {
		return m.updateSavedMoments(msg), nil
	}
	if m.MediaBookmarks.Open {
		return m.updateMediaBookmarks(msg), nil
	}
	if m.Chapters.Open {
		return m.updateChapterKey(key), nil
	}
	if m.Transcript.Open {
		if key == "v" && !m.Transcript.Searching && m.Transcript.Versions > 1 && m.Transcript.Cancel == nil && m.PlayingEntryID == m.Transcript.RootID {
			return m.loadTranscriptVersion((m.Transcript.Version + 1) % m.Transcript.Versions)
		}
		return m.updateTranscriptKey(msg), nil
	}
	if m.ContinueListening.Open {
		return m.updateContinueListening(msg.String()), nil
	}
	if m.Podcasts.Open {
		return m.updatePodcasts(msg)
	}
	if m.HelpOpen {
		switch key {
		case "esc", "?":
			m.HelpOpen = false
		case "up", "k":
			m.HelpOffset = max(0, m.HelpOffset-1)
		case "down", "j":
			m.HelpOffset = min(m.HelpOffset+1, max(0, len(m.keyHelpRows())-m.infoListRows()))
		}
		return m, nil
	}
	if key == "?" && m.StationRepair.Catalog == nil && !m.EditingStationSearch &&
		!m.HistorySearchOpen && !m.HealthSearchOpen && !m.LibraryPicker.Searching {
		m.HelpOpen = true
		m.HelpOffset = 0
		return m, nil
	}

	if m.StationRepair.Catalog != nil {
		return m.updateStationRepair(msg)
	}

	if m.RelatedTracks.Open {
		return m.updateRelatedTracks(key), nil
	}
	if m.Discovery.Open {
		return m.updateDiscoveryKey(msg)
	}
	if m.TrackDetailsOpen {
		if key == "C" {
			m.RecordingConnections = recordingConnectionView{Open: true}
			return m, nil
		}
		return m.updateTrackContextKey(key)
	}
	if m.FollowMode && m.CommandMode == controls.ModeNone && key == "esc" {
		m.FollowMode = false
		return m, nil
	}

	if m.PinnedPickerOpen {
		return m.updatePinnedPicker(key), nil
	}

	if m.MoodPickerOpen {

		switch key {

		case "esc":
			m.MoodPickerOpen = false
			return m, nil

		case "up", "k":

			if m.MoodIndex > 0 {
				m.MoodIndex--
			}

			return m, nil

		case "down", "j":

			if m.MoodIndex < len(radio.MoodFamilies)-1 {
				m.MoodIndex++
			}

			return m, nil

		case "f":
			if len(radio.MoodFamilies) > 0 {
				m = m.togglePinnedIntent(radio.MoodIntent(radio.MoodFamilies[m.MoodIndex]))
			}
			return m, nil

		case "enter":
			if len(radio.MoodFamilies) > 0 {
				m = m.startExplicitIntent(radio.MoodIntent(radio.MoodFamilies[m.MoodIndex]))
			}
			return m, nil

		}

		return m, nil

	}

	if m.GenrePickerOpen {

		genres := radio.Genres()

		switch key {

		case "esc":
			m.GenrePickerOpen = false
			return m, nil

		case "up", "k":

			if m.GenreIndex > 0 {
				m.GenreIndex--
			}

			return m, nil

		case "down", "j":

			if m.GenreIndex < len(genres)-1 {
				m.GenreIndex++
			}

			return m, nil

		case "enter":
			if len(genres) > 0 {
				m = m.startIntent(radio.GenreIntent(genres[m.GenreIndex]), "")
			}
			return m, nil

		}

		return m, nil

	}

	if m.VibePickerOpen {

		switch key {

		case "esc":
			m.VibePickerOpen = false
			return m, nil

		case "up", "k":

			if m.VibeIndex > 0 {
				m.VibeIndex--
			}

			return m, nil

		case "down", "j":

			if m.VibeIndex < len(radio.Presets)-1 {
				m.VibeIndex++
			}

			return m, nil

		case "f":
			if len(radio.Presets) > 0 {
				m = m.togglePinnedIntent(radio.VibeIntent(radio.Presets[m.VibeIndex]))
			}
			return m, nil

		case "enter":
			if len(radio.Presets) > 0 {
				m = m.startExplicitIntent(radio.VibeIntent(radio.Presets[m.VibeIndex]))
			}
			return m, nil

		}

		return m, nil

	}

	if m.ObservationHistoryOpen {

		switch key {

		case "esc", "o":
			m.ObservationHistoryOpen = false
			return m, nil

		}

		return m, nil

	}

	if m.StationHealthOpen {
		return m.updateStationHealth(msg)
	}

	if m.PlaybackInspectorOpen {
		switch key {
		case "x":
			m = m.saveDiagnosticReport()
		case "esc", "p":
			m.PlaybackInspectorOpen = false
		case "up", "k":
			m.PlaybackInspectorOffset = max(0, m.PlaybackInspectorOffset-1)
		case "down", "j":
			m.PlaybackInspectorOffset = min(m.PlaybackInspectorOffset+1, max(0, len(m.playbackInspectorRows())-m.infoListRows()))
		}
		return m, nil
	}

	if m.TrendsOpen {
		switch key {
		case "esc":
			m.TrendsOpen = false
		case "tab":
			m.TrendsMonth = !m.TrendsMonth
			m.TrendsOffset = 0
		case "m":
			m.TrendsTime = !m.TrendsTime
			m.TrendsOffset = 0
		case "up", "k":
			m.TrendsOffset = max(0, m.TrendsOffset-1)
		case "down", "j":
			m.TrendsOffset = min(m.TrendsOffset+1, max(0, len(m.trendsRows(time.Now()))-m.infoListRows()))
		}
		return m, nil
	}
	if m.SavedTracksOpen && !m.LibraryPicker.Matches {
		return m.updateSavedTracks(key)
	}
	if m.StationReasonsOpen {
		switch key {
		case "l":
			m = m.toggleStationFeedback(m.CurrentStationID)
		case "esc":
			m.StationReasonsOpen = false
		case "up", "k":
			m.StationReasonsOffset = max(0, m.StationReasonsOffset-1)
		case "down", "j":
			m.StationReasonsOffset = min(m.StationReasonsOffset+1, max(0, len(m.StationReasons)+1-m.infoListRows()))
		}
		return m, nil
	}
	if m.SessionSummariesOpen {
		switch key {
		case "esc", "u":
			m.SessionSummariesOpen = false
		case "up", "k":
			m.SessionSummariesOffset = max(0, m.SessionSummariesOffset-1)
		case "down", "j":
			m.SessionSummariesOffset = min(m.SessionSummariesOffset+1, max(0, len(m.sessionSummaries())-1))
		}
		return m, nil
	}
	if m.HistoryDetail != nil {
		switch key {
		case "L":
			return m.findLocalRelink(m.HistoryDetail.Media)
		case "w":
			artist, title := m.historyRelatedTrack()
			m = m.openTrackBrowserSearch(artist, title)
		case "m":
			m = m.openMediaBookmarks(m.HistoryDetail.Media)
		case "esc", "h":
			m.HistoryDetail = nil
		case "f":
			artist, title := m.historyRelatedTrack()
			m = m.saveTrack(artist, title, m.HistoryDetail.Media)
		case "l":
			artist, title := m.historyRelatedTrack()
			return m.openRelatedTracks(artist, title)
		case "a":
			if m.HistoryDetail.Kind == history.KindMedia {
				m = m.enqueueMedia(m.HistoryDetail.Media)
			}
		case "p":
			if m.HistoryDetail.Kind == history.KindMedia {
				m = m.playHistoryDetail(true)
			}
		case "r":
			m = m.playHistoryDetail(false)
		}
		return m, nil
	}

	if m.ListeningHistoryOpen {
		if m.HistoryPrivacy.Open {
			return m.updateHistoryPrivacy(msg), nil
		}
		if m.HistoryExport.Open {
			return m.updateHistoryExport(msg), nil
		}
		if m.HistorySearchOpen {
			return m.updateHistorySearch(msg), nil
		}

		switch key {
		case "p":
			m = m.openHistoryPrivacy()
		case "x":
			m = m.openHistoryExport()
		case "/":
			m.HistorySearchOpen = true
			m.HistorySearchDraft = m.HistorySearch.Query
			m.HistorySearchError = ""

		case "esc", "h":
			m.ListeningHistoryOpen = false

		case "enter":
			entries := m.filteredListeningEntries()
			if len(entries) > 0 {
				entry := entries[len(entries)-1-min(m.ListeningHistoryOffset, len(entries)-1)]
				m.HistoryDetail = &entry
			}

		case "tab":
			m.ListeningHistoryFilter = (m.ListeningHistoryFilter + 1) % len(historyFilters)
			m.ListeningHistoryOffset = 0

		case "up", "k":
			m.ListeningHistoryOffset = min(m.ListeningHistoryOffset+1, m.maxListeningHistoryOffset())

		case "down", "j":
			m.ListeningHistoryOffset = max(m.ListeningHistoryOffset-1, 0)
		}

		return m, nil

	}

	if m.StationPickerOpen {
		if m.EditingStationSearch {
			switch key {
			case "enter", "esc":
				m.EditingStationSearch = false
			default:
				m.StationSearch = editLine(m.StationSearch, msg)
				m.StationIndex = 0
			}
			return m, nil
		}
		return m.updateStationPicker(key), nil
	}

	if m.LibraryPicker.Open {
		if m.LibraryPicker.Remote != "" {
			if next, cmd, handled := m.updateRemoteMusic(key); handled {
				return next, cmd
			}
		}
		if m.LibraryPicker.Remote != "" && m.LibraryPicker.Searching && key == "enter" {
			return m.searchRemoteMusic()
		}
		if m.LibraryPicker.Remote == "" && !m.LibraryPicker.Matches && !m.LibraryPicker.Searching && key == "r" {
			return m.scanLocalLibrary(true)
		}
		return m.updateLocalLibrary(msg), nil
	}
	if m.MediaQueueOpen {
		if m.NamedQueues.Mode == "" && key == "l" && len(m.MediaQueue) > 0 && !m.SkippedQueueOpen {
			return m.findLocalRelink(m.MediaQueue[min(m.MediaQueueIndex, len(m.MediaQueue)-1)])
		}
		if m.NamedQueues.Mode != "" {
			return m.updateNamedQueues(msg), nil
		}
		return m.updateMediaQueue(key), nil
	}

	if m.YouTubePickerOpen {

		items := youtubeItems()

		switch key {

		case "esc":

			m.YouTubePickerOpen = false
			return m, nil

		case "up", "k":

			if m.YouTubeIndex > 0 {
				m.YouTubeIndex--
			}

			return m, nil

		case "down", "j":

			if m.YouTubeIndex <
				len(items)-1 {

				m.YouTubeIndex++
			}

			return m, nil

		case "a", "enter":

			if len(items) == 0 {
				return m, nil
			}

			item :=
				items[m.YouTubeIndex]

			if key == "a" {
				return m.enqueueMedia(item), nil
			}

			var loaded bool
			m, loaded = m.loadSourceMedia(item)
			if !loaded {
				return m, nil
			}

			m.YouTubePickerOpen =
				false

			return m, nil
		}

		return m, nil
	}

	if m.homeActive() && !m.FollowMode &&
		m.CommandMode == controls.ModeNone {
		items := m.availableHomeItems()

		switch key {
		case "H":
			return m.openHomeLayout(), nil
		case "h":
			return m.applyControlAction(controls.ActionOpenHistory)

		case "up", "k":

			if m.HomeIndex > 0 {
				m.HomeIndex--
			}

			return m, nil

		case "down", "j":

			if m.HomeIndex <
				len(items)-1 {

				m.HomeIndex++
			}

			return m, nil

		case "enter":

			if len(items) == 0 {
				return m, nil
			}

			if m.HomeIndex < 0 ||
				m.HomeIndex >= len(items) {

				m.HomeIndex = 0
			}

			item := items[m.HomeIndex]
			if item.Action == controls.ActionSuggestedIntent {
				return m.startIntent(item.Intent, ""), nil
			}
			return m.applyControlAction(item.Action)

		}

	}

	if key == "ctrl+k" {
		return m.openPalette(), nil
	}
	if action, ok := m.CustomShortcuts[key]; ok && m.CommandMode == controls.ModeNone {
		return m.applyControlAction(action)
	}
	action := controls.Resolve(
		m.CommandMode,
		key,
	)

	return m.applyControlAction(
		action,
	)

}
