package controls

func Resolve(
	mode Mode,
	key string,
) Action {

	if key == "esc" {

		if mode != ModeNone {
			return ActionCancel
		}

		return ActionNone
	}

	switch mode {

	case ModeNone:

		switch key {

		case "/":
			return ActionSearchSources
		case "ctrl+c", "q":
			return ActionQuit

		case "c":
			return ActionEnterControls

		case "t":
			return ActionEnterTune

		case "e":
			return ActionEnterEnhancements

		case "i":
			return ActionEnterInfo

		}

	case ModeControls:

		switch key {
		case "left":
			return ActionSeekBack
		case "right":
			return ActionSeekForward

		case "s":
			return ActionStopPlayback

		case "x":
			return ActionTakeMeSideways
		case "d":
			return ActionHideCurrentStation
		case "e":
			return ActionEncore
		case "r":
			return ActionSurpriseMe
		case "g":
			return ActionGoDeeper
		case "k":
			return ActionKeepCookin

		case "[":
			return ActionCoolItDown

		case "]":
			return ActionGoHarder

		case "b":
			return ActionBack

		case "n":
			return ActionNext

		case "p":
			return ActionTogglePause

		case "m":
			return ActionToggleMute

		case "v":
			return ActionEnterVolume

		}

	case ModeVolume:

		switch key {

		case "up":
			return ActionVolumeUp

		case "down":
			return ActionVolumeDown

		}

	case ModeTune:

		switch key {
		case "b":
			return ActionStationDirectory
		case "i":
			return ActionImportStationFeed

		case "s":
			return ActionOpenStations
		case "w":
			return ActionOpenSpokenStations

		case "f":
			return ActionOpenFavoriteStations
		case "d":
			return ActionOpenHiddenStations

		case "g":
			return ActionOpenGenres

		case "m":
			return ActionOpenMoods

		case "v":
			return ActionOpenVibes

		case "y":
			return ActionOpenYouTube
		case "l":
			return ActionOpenLocalMusic
		case "p":
			return ActionOpenPodcasts
		case "n":
			return ActionOpenNavidrome
		case "j":
			return ActionOpenJellyfin
		case "q":
			return ActionOpenMediaQueue

		}

	case ModeEnhancements:

		switch key {
		case "v":
			return ActionToggleASCIIVisualizer
		case "w":
			return ActionTrackBrowserSearch
		case "h":
			return ActionOpenChapters
		case "m":
			return ActionOpenMediaBookmarks
		case "s":
			return ActionSpokenSpeed
		case "p":
			return ActionOpenTranscript

		case "l":
			return ActionToggleLyrics
		case "t":
			return ActionTrackDetails
		case "r":
			return ActionRelatedTracks
		case "b":
			return ActionSaveTrack

		}

	case ModeInfo:

		switch key {
		case "c":
			return ActionOpenShowCalendar
		case "d":
			return ActionProviderDiagnostics
		case "t":
			return ActionOpenListeningTrends
		case "b":
			return ActionOpenSavedTracks
		case "w":
			return ActionStationReasons

		case "f":
			return ActionFollowMode

		case "p":
			return ActionPlaybackInspector
		case "u":
			return ActionSessionSummaries

		case "o":
			return ActionOpenObservations

		case "h":
			return ActionOpenHistory

		case "s":
			return ActionOpenStationHealth

		}

	}

	return ActionNone
}
