package controls

type Action int

const (
	ActionNone Action = iota

	ActionQuit
	ActionCancel

	ActionEnterControls
	ActionEnterTune
	ActionEnterEnhancements
	ActionEnterInfo
	ActionEnterVolume

	ActionBack
	ActionNext
	ActionTogglePause
	ActionToggleMute
	ActionVolumeUp
	ActionVolumeDown

	ActionOpenStations
	ActionStationCollections
	ActionOpenSpokenStations
	ActionOpenGenres
	ActionOpenMoods
	ActionOpenVibes
	ActionOpenYouTube

	ActionToggleLyrics

	ActionOpenObservations
	ActionOpenHistory
	ActionOpenStationHealth
	ActionStopPlayback
	ActionPlaybackInspector
	ActionTakeMeSideways
	ActionOpenFavoriteStations
	ActionCoolItDown
	ActionOpenHiddenStations
	ActionHideCurrentStation
	ActionEncore
	ActionSurpriseMe
	ActionGoDeeper
	ActionSessionSummaries
	ActionGoHarder
	ActionKeepCookin
	ActionResumeSession
	ActionOpenPinnedIntents
	ActionTrackDetails
	ActionRelatedTracks
	ActionFollowMode
	ActionOpenListeningTrends
	ActionOpenSavedTracks
	ActionSaveTrack
	ActionStationReasons
	ActionSuggestedIntent
	ActionOpenLocalMusic
	ActionOpenMediaQueue
	ActionOpenNavidrome
	ActionOpenJellyfin
	ActionSeekBack
	ActionSeekForward
	ActionProviderDiagnostics
	ActionContinueListening
	ActionOpenPodcasts
	ActionStationDirectory
	ActionImportStationFeed
	ActionResumeEpisode
	ActionOpenTranscript
	ActionOpenChapters
	ActionOpenMediaBookmarks
	ActionSavedMoments
	ActionDJNoteLibrary
	ActionSpokenSpeed
	ActionSearchSources
	ActionDiscoveryRecap
	ActionDJSet
	ActionResumeDJSet
	ActionOpenMusicLinks
	ActionTrackBrowserSearch
	ActionResumeRadioInterlude
	ActionOpenShowCalendar
	ActionToggleASCIIVisualizer
)
