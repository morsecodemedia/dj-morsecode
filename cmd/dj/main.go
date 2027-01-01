package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/applemusic"
	trackcontext "github.com/morsecodemedia/dj-morsecode/internal/context"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/enrichment"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/lastfm"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/musicbrainz"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
	"github.com/morsecodemedia/dj-morsecode/internal/youtube"
)

type lyricsState int

const stationRotationInterval = 30 * time.Minute
const stationTuneGracePeriod = 15 * time.Second

const (
	lyricsUnavailable lyricsState = iota
	lyricsLocal
	lyricsUser
	lyricsSearching
	lyricsRemote
	lyricsJellyfin
	lyricsRejected
)

func (s lyricsState) String() string {

	switch s {

	case lyricsLocal:
		return "LOCAL"
	case lyricsUser:
		return "LOCAL LRC"

	case lyricsSearching:
		return "SEARCHING"

	case lyricsRemote:
		return "LRCLIB"
	case lyricsJellyfin:
		return "Jellyfin"
	case lyricsRejected:
		return "REJECTED"

	default:
		return "UNAVAILABLE"

	}

}

type model struct {
	FiniteMediaRetried         bool
	PlaybackOutput             playbackOutput
	PlaybackOutputChecked      time.Time
	PlaybackOutputCheckPending bool
	ASCIIVisualizer            *asciiVideoModel
	PlaySchedule               playScheduleState
	QueueOwnerID               string
	QueueHandoffPending        bool
	CompactSchedule            compactSchedule
	ExtraRemoteLibraries       remoteLibraries
	StationRandom              func(int) int
	RadioMetadataOrder         radioMetadataOrder
	CatalogMaintenance         catalogMaintenanceView
	CatalogConflicts           map[string][]string
	ListeningReport            listeningReportView
	RecordingConnections       recordingConnectionView
	AudiobookShelf             audiobookShelf
	SpokenItemPreference       spokenPreference
	SpokenOutroSkipped         bool
	ExcerptRoot                int64
	ExcerptEnd                 time.Duration
	TranscriptLibrary          transcriptLibrary
	BatchRelink                batchRelinkView
	LibraryChangeScan          libraryChangeScan
	ProgrammingControls        programmingControls
	RotationPreview            bool
	MixedStage                 mixedSetStage
	DJSchedule                 djScheduleView
	ShowCalendar               showCalendar
	CustomShortcuts            map[string]controls.Action
	LastPlaybackTick           time.Time
	LastStationRetry           time.Time

	QueueUndo                    queueRemovalUndo
	TrackUndo                    savedTrackUndo
	LastSharedRefresh            time.Time
	StationCollections           stationCollectionsView
	HistoryExport                historyExportView
	LocalLyric                   localLyricImport
	NoteLibrary                  djNoteLibrary
	StationClassificationRequest uint64
	DJSetProgressPath            string
	DJSetSavedAt                 time.Time
	SavedDJSetProgress           djSetProgress
	SavedMoments                 savedMomentsView
	NamedQueues                  namedQueueView
	PersonalNoteEditor           personalDJNoteEditor
	PersonalTrackNote            metadata.TrackNote
	MediaBookmarks               mediaBookmarkView
	PodcastRelay                 *remote.StreamRelay
	RadioRelay                   *remote.StreamRelay
	DirectRadioRelay             bool
	DJSet                        djSet
	DJStageEditor                djStageEditor
	DJSetRecaps                  setRecapView
	FollowedRadioShows           followedRadioShowView
	ShowGuide                    showGuide
	ListeningProfiles            listeningProfilesView
	ProfileBaseline              *listeningProfile
	ProviderDiagnostics          providerDiagnostics
	AudioLeveling                audioLeveling
	AudioLevelOpen               bool
	AudioLevelIndex              int
	AppliedAudioLevel            int
	AudioLevelStatus             string
	ProviderConfigErrors         map[string]bool
	Palette                      commandPalette
	Discovery                    discoveryView
	ListeningProjection          *listeningProjection
	Width                        int
	Height                       int
	Song                         music.Song
	OnAir                        bool
	CurrentCue                   int
	RadioLyricsClock             radioLyricClock
	RadioLyricTrace              *radioLyricTrace
	RadioCalibrationChecked      time.Time
	RecordingLyricOffset         time.Duration
	LyricsRequest                uint64
	LyricProviderRecordID        int
	LyricMatchReason             string
	LyricsCancel                 context.CancelFunc
	RadioLyricsProvisional       bool
	RadioLyricDisplayRecorded    bool
	PublisherRecordingVerified   bool
	RadioLyricsLiveVersion       bool
	RadioPublisherCancel         context.CancelFunc
	RadioTrackGeneration         uint64
	Player                       *player.Player
	NowPlaying                   string
	LastTrack                    string
	PlaybackItem                 metadata.PlaybackItem
	AudiobookParts               audiobookPartsView
	PlayingBook                  audiobookParts
	SourceMedia                  source.MediaItem
	LyricsState                  lyricsState
	LyricsLookupDuration         time.Duration
	LyricsVisible                bool
	EnrichmentService            *enrichment.Service
	EnrichmentMatch              metadata.EnrichmentMatch
	EnrichmentStatus             metadata.MatchStatus
	TrackDetailsOpen             bool
	TrackDetailsOffset           int
	Discoverer                   source.Discoverer
	RelatedTracks                relatedTracksView
	FollowMode                   bool
	StreamPreference             radio.StreamPreference
	TrackContext                 metadata.TrackContext
	ContextService               *trackcontext.Service
	ObservationService           *observation.Service
	ObservationHistory           *observation.ListeningSink
	RadioListening               observation.RadioListening
	ConfirmedRadioID             string
	CommandMode                  controls.Mode
	HomeLayout                   homeLayout
	HomeLayoutEditor             homeLayoutEditor
	HomeIndex                    int
	StationPickerOpen            bool
	Editor                       stationEditor
	LyricPicker                  lyricPicker
	ArtistCredits                artistCreditsView
	ArtistProfiles               *musicbrainz.ArtistContextProvider
	ReducedStations              *radio.StationMarks
	StationSearch                string
	EditingStationSearch         bool
	HiddenStationsOnly           bool
	HiddenStations               *radio.StationMarks
	HiddenStationsError          error
	FavoriteStationsOnly         bool
	SpokenStationsOnly           bool
	Favorites                    *radio.Favorites
	FavoritesError               error
	PinnedIntents                *radio.StationMarks
	PinnedPickerOpen             bool
	PinnedIndex                  int
	SessionPath                  string
	SavedSession                 programmedSession
	PlaybackInspectorOpen        bool
	PlaybackInspectorOffset      int
	ListeningHistoryFilter       int
	HistoryDetail                *history.Entry
	HistorySearch                historySearch
	HistorySearchOpen            bool
	HistorySearchDraft           string
	HistorySearchError           string
	TrendsOpen                   bool
	TrendsMonth                  bool
	TrendsTime                   bool
	ListeningSample              listeningSample
	TrendsOffset                 int
	MusicLinks                   musicLinksView
	SavedTrackPlayback           *observation.SavedTrack
	SavedTracksOpen              bool
	SavedTracksIndex             int
	StationReasonsOpen           bool
	StationReasonsOffset         int
	StationReasons               []string
	SessionSummariesOpen         bool
	SessionSummariesOffset       int
	ListeningHistoryOpen         bool
	ListeningHistoryOffset       int
	ObservationHistoryOpen       bool
	StationHealthOpen            bool
	EndpointHealthOpen           bool
	UnobservedHealthOnly         bool
	HealthSearchOpen             bool
	HealthSearch                 string
	HealthSearchDraft            string
	DuplicateReview              stationDuplicateReview
	DuplicateReviewRequest       uint64
	FeedImport                   stationFeedImport
	StationRepair                stationRepair
	StationRepairRequest         uint64
	StationHealthIndex           int
	VibePickerOpen               bool
	MoodPickerOpen               bool
	GenrePickerOpen              bool
	MusicRoots                   map[string]string
	MusicDirectory               string
	Navidrome                    *navidrome.Client
	Jellyfin                     *jellyfin.Client
	AppleMusic                   *applemusic.Catalog
	LibraryPicker                libraryPicker
	StationVariety               stationVariety
	VarietyOpen                  bool
	VarietyField                 int
	VarietyStatus                string
	LocalRelink                  localRelinkView
	QueuePreflight               queuePreflight
	SmartQueues                  smartQueueView
	RadioInterlude               radioInterlude
	RadioInterludeRevision       string
	MediaQueuePath               string
	MediaQueue                   []source.MediaItem
	SkippedMedia                 []skippedMedia
	SkippedQueueOpen             bool
	PlayingFromQueue             bool
	Directory                    stationDirectory
	EpisodeCachePath             string
	EpisodeCache                 map[string]podcast.Feed
	EpisodeStatusPath            string
	EpisodeRecords               map[string]episodeRecord
	PodcastPath                  string
	PodcastSubscriptions         []podcastSubscription
	Podcasts                     podcastView
	ContinueListening            continueListeningView
	HistoryRetention             historyRetentionView
	HistoryPrivacy               historyPrivacyView
	SleepTimer                   sleepTimer
	EpisodeDownloadRequest       uint64
	Transcript                   transcriptView
	Chapters                     chapterView
	SpokenSpeedPath              string
	SpokenSpeed                  float64
	AppliedSpeed                 float64
	MediaProgressPath            string
	MediaPositions               map[string]time.Duration
	MediaProgressAt              time.Time
	MediaProgressConflict        string
	MediaProgressStarted         bool
	PendingMediaOffset           time.Duration
	HelpOpen                     bool
	HelpOffset                   int
	MediaQueueOpen               bool
	MediaQueueIndex              int
	MediaIdleSince               time.Time
	YouTubePickerOpen            bool
	YouTubeIndex                 int
	MoodIndex                    int
	GenreIndex                   int
	VibeIndex                    int
	StationIndex                 int
	CurrentStationID             string
	PlaybackGeneration           uint64
	StationHistory               radio.History
	ActiveIntent                 radio.Intent
	LastPlayback                 playbackSnapshot
	PlaybackIncidents            []playbackIncident
	RecoveryStarted              time.Time
	DJNote                       string
	DJNoteForTrack               bool
	TrackPopups                  trackPopups
	LastDJNote                   time.Time
	PlaybackStatus               string
	PlayingEntryID               int64
	PendingNavigation            *radio.History
	StationEndpoints             []string
	StationEndpoint              string
	StationIdleSince             time.Time
	RecoveringStation            bool
	EndpointEvents               []string
	PendingEnergy                int
	LastStationConfirmedAt       time.Time
	StationRotation              stationRotation
	PendingEntryID               int64
	PendingMedia                 source.MediaItem
	PendingStationID             string
	PendingSince                 time.Time
	FailedStationIDs             []string
}

func (m model) CurrentStation() (*radio.Station, bool) {

	if m.CurrentStationID == "" {
		return nil, false
	}

	return radio.Find(
		m.CurrentStationID,
	)

}

func (m model) failStation(
	stationID string,
) model {

	if stationID == "" {
		return m
	}

	for _, id := range m.FailedStationIDs {

		if id == stationID {
			return m
		}

	}

	m.FailedStationIDs = append(
		m.FailedStationIDs,
		stationID,
	)

	return m

}

func (m model) clearTrackState() model {

	m = m.clearTrackNote()
	m.LocalLyric = localLyricImport{}
	m.NowPlaying = ""
	m.LastTrack = ""
	m.TrackPopups = trackPopups{}

	m.Song = music.Song{}
	m.CurrentCue = 0
	m.LyricsState = lyricsUnavailable
	m.LyricsLookupDuration = 0
	m = m.cancelLyricsLookup().cancelRadioPublisherLookup()
	m.RadioLyricsClock = radioLyricClock{}
	m.RecordingLyricOffset = 0
	m.RadioTrackGeneration++
	m.RadioLyricsLiveVersion = false

	m.TrackContext = metadata.TrackContext{}
	if !m.PersonalNoteEditor.Library {
		m.PersonalNoteEditor = personalDJNoteEditor{}
	}
	m.PersonalTrackNote = metadata.TrackNote{}
	m.EnrichmentMatch = metadata.EnrichmentMatch{}
	m.EnrichmentStatus = metadata.MatchNone

	return m

}

func (m *model) observeStation(
	kind observation.StationKind,
	stationID string,
) {
	if kind == observation.StationTuneRequested {
		m.resetRadioListening()
	}

	if m.ObservationService == nil {
		return
	}

	_, _, _ = m.ObservationService.ObserveStation(
		kind,
		stationID,
	)

}

func (m model) observePlayback(
	item metadata.PlaybackItem,
	stationID string,
	trackID string,
) {

	if m.ObservationService == nil {
		return
	}

	_, _, _ = m.ObservationService.ObservePlayback(
		item,
		stationID,
		trackID,
	)

}

func (m model) observeMedia(
	item source.MediaItem,
) {

	if m.ObservationService == nil {
		return
	}

	_, _, _ =
		m.ObservationService.ObserveMedia(
			item,
		)

}

func (m model) tuneStation(station *radio.Station) model {
	if station == nil {
		return m
	}
	next, _ := m.loadStation(*station)
	return next
}

func (m model) nextStation() model {

	if m.ActiveIntent.Active() {

		if station, reasons, ok := m.programmedStation(); ok {
			return m.tuneWithReasons(station, reasons)
		}
		return m
	}

	current, ok :=
		m.CurrentStation()

	if !ok {
		return m
	}

	station, ok := m.adjacentVisibleStation(current.ID, radio.Next)
	if !ok {
		return m
	}

	return m.tuneStation(
		station,
	)

}

func (m model) previousStation() model {

	if m.ActiveIntent.Active() {
		return m
	}

	current, ok :=
		m.CurrentStation()

	if !ok {
		return m
	}

	station, ok := m.adjacentVisibleStation(current.ID, radio.Previous)
	if !ok {
		return m
	}

	return m.tuneStation(
		station,
	)

}

func (m model) tuneHistory(tune radio.Tune, history radio.History) model {
	station, ok := radio.Find(tune.StationID)
	if !ok {
		return m
	}
	next, loaded := m.loadStation(*station)
	if loaded {
		next.PendingNavigation = &history
		next.StationReasons = []string{"Returned to a station from navigation history."}
	}
	return next
}

func (m model) shouldRotateStation(
	now time.Time,
) bool {

	if !m.ActiveIntent.Active() {
		return false
	}

	return !m.LastStationConfirmedAt.IsZero() &&
		now.Sub(m.LastStationConfirmedAt) >= stationRotationInterval
}

func (m model) playbackPosition() time.Duration {
	if m.CurrentStationID == "" {
		return m.LastPlayback.Position
	}
	if !m.RadioLyricsClock.anchored || m.RadioLyricsClock.track != m.LastTrack {
		return 0
	}
	return max(0, m.RadioLyricsClock.elapsed+m.RadioLyricsClock.correction)
}

func (m model) enterCommandMode(
	mode controls.Mode,
) model {

	m.CommandMode = mode

	return m
}

func (m model) leaveCommandMode() model {

	m.CommandMode = controls.ModeNone

	return m
}

func (m model) footerText() string {
	if m.DJSet.active() && m.CommandMode == controls.ModeNone {
		remaining := max(0, m.DJSet.length()-time.Since(m.DJSet.Started)).Round(time.Second)
		return fmt.Sprintf("DJ Set • %s • %s left • c controls • t tune • i info", setStages[m.DJSet.Phase], remaining)
	}

	switch m.CommandMode {

	case controls.ModeControls:
		if m.SourceMedia.Valid() {
			return fmt.Sprintf("CONTROLS • ← back 15s • → forward 30s • s stop • %s • %s • %s • esc back", m.pauseControlLabel(), m.muteControlLabel(), m.volumeControlLabel())
		}
		return fmt.Sprintf(
			"CONTROLS • b previous • n next • s stop • %s • %s • %s\nx sideways • [ cool it down • ] go harder\nk keep cookin’ • e encore • r surprise me • g go deeper • d hide station • esc cancel",
			m.pauseControlLabel(),
			m.muteControlLabel(),
			m.volumeControlLabel(),
		)

	case controls.ModeVolume:

		if m.Player == nil {
			return "VOLUME • ↑ louder • ↓ quieter • esc back"
		}

		return fmt.Sprintf(
			"VOLUME • %.0f%% • ↑ louder • ↓ quieter • esc back",
			m.Player.Volume(),
		)

	case controls.ModeTune:

		return "TUNE • s stations • w news/talk • f favorites • d hidden • g genres • m moods • v vibes • y youtube\nl local music • n navidrome • j jellyfin • p podcasts • b radio directory • i import M3U • q queue • esc cancel"

	case controls.ModeEnhancements:
		if m.SourceMedia.Kind == source.MediaAudiobook {
			return fmt.Sprintf("ENHANCEMENTS • v ASCII visualizer (off) • h chapters • m moments • s speed %g× • esc back", m.spokenSpeed())
		}
		if m.SourceMedia.Ref.Source.Kind == source.KindPodcast {
			return fmt.Sprintf("ENHANCEMENTS • v ASCII visualizer (off) • p transcript • h chapters • m moments • s speed %g× • esc back", m.spokenSpeed())
		}

		return "ENHANCEMENTS • v ASCII visualizer (off) • l lyrics • t track context • r related tracks\nb save track • w music search • esc cancel"

	case controls.ModeInfo:

		return "INFO • c show calendar • o observations • h history • s station health\np playback • u sessions • f follow mode\nw why this station • t trends • b saved tracks • d providers • esc cancel"

	default:

		return "c controls • t tune • e enhancements • i info • q sign off"

	}

}

func (m model) pauseControlLabel() string {

	if m.Player != nil &&
		m.LastPlayback.Paused {

		return "p resume"
	}

	return "p pause"

}

func (m model) muteControlLabel() string {

	if m.Player != nil &&
		m.LastPlayback.Muted {

		return "m unmute"
	}

	return "m mute"

}

func (m model) volumeControlLabel() string {

	if m.Player == nil {
		return "v volume"
	}

	volume := m.LastPlayback.Volume

	return fmt.Sprintf(
		"v volume %.0f%%",
		volume,
	)

}

func youtubeItems() []source.MediaItem {

	catalog := youtube.NewCatalog(
		youtube.Curated,
	)

	items, err := catalog.Items(
		context.Background(),
	)
	if err != nil {
		return nil
	}

	return items

}

func (m model) Init() tea.Cmd {
	return tick()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {

	switch msg := msg.(type) {

	case artistCreditMsg:
		return m.updateArtistCredit(msg), nil

	case lyricAlternativesMsg:
		return m.updateLyricAlternatives(msg), nil

	case stationPreviewMsg:
		return m.updateStationPreview(msg)

	case appleMusicOpenedMsg:
		if m.Discovery.Open && m.Discovery.Request == msg.Request && msg.Err != nil {
			m.Discovery.Status = "Could not open Apple Music in the browser: " + msg.Err.Error()
		}
		return m, nil

	case musicLinkOpenedMsg:
		if msg.err != nil {
			status := "Could not open the browser: " + msg.err.Error()
			if msg.ContextSearch {
				m.PlaybackStatus = status
			} else if m.MusicLinks.Open {
				m.MusicLinks.Status = status
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.ASCIIVisualizer != nil {
			return m.updateASCIIVisualizer(msg)
		}
		return m.updateKey(msg)

	case tea.WindowSizeMsg:
		if m.ASCIIVisualizer != nil {
			m.ASCIIVisualizer.width, m.ASCIIVisualizer.height = msg.Width, msg.Height
		}
		return m.updateWindowSize(msg)
	case asciiVideoTick:
		if m.ASCIIVisualizer != nil {
			return m.updateASCIIVisualizer(msg)
		}
		return m, nil

	case tickMsg:
		m = m.notePlaybackWake(time.Time(msg)).refreshSharedPlaybackState(time.Time(msg)).refreshQueueHandoff(time.Time(msg)).refreshCompactSchedule(time.Time(msg))
		m, reminder := m.showReminders(time.Time(msg))
		m, blindMusic := m.requestBlindRemoteMusic(time.Time(msg))
		if m.PlaySchedule.Enabled {
			m = m.tickPlaySchedule(time.Time(msg))
		} else {
			m = m.tickDJSchedule(time.Time(msg))
		}
		m, libraryUpdate := m.watchLocalLibrary(time.Time(msg))
		m, outputUpdate := m.watchPlaybackOutput(time.Time(msg))
		var agenda tea.Cmd
		if view := m.ShowCalendar.Agenda; view != nil && strings.TrimSpace(os.Getenv(agendaVideoKeyEnv)) != "" &&
			time.Time(msg).Sub(view.videoCheck) >= agendaVideoRefreshInterval {
			m, agenda = m.loadUnifiedCalendar(false, "", time.Time(msg))
		}
		return m, tea.Batch(m.samplePlayback(), reminder, blindMusic, libraryUpdate, outputUpdate, agenda)
	case unifiedCalendarLoaded:
		return m.receiveUnifiedCalendar(msg), nil
	case calendarActionResult:
		if view := m.ShowCalendar.Agenda; view != nil {
			if msg.err != nil {
				view.status = "Calendar action did not complete."
			} else if msg.reload {
				return m.loadUnifiedCalendar(false, "", time.Now())
			} else {
				view.status = msg.status
			}
		}
		return m, nil
	case blindRemoteMusicResult:
		return m.receiveBlindRemoteMusic(msg), nil
	case playbackOutputResult:
		m.PlaybackOutputCheckPending = false
		if msg.message != "" {
			m.PlaybackOutput = playbackOutput{}
			m.PlaybackStatus = msg.message
		}
		return m, nil
	case playbackSampleMsg:
		return m.updatePlaybackSample(msg)

	case jellyfinLyricsMsg:
		return m.updateJellyfinLyrics(msg), nil
	case radioPublisherLyricsMsg:
		return m.receiveRadioPublisherLyrics(msg, time.Now())
	case lrclibSongMsg:
		return m.updateLyrics(msg)

	case connectionOpenedMsg:
		if msg.Err != nil {
			m.RecordingConnections.Status = "Could not open MusicBrainz."
		}
		return m, nil
	case enrichmentMsg:
		return m.updateEnrichment(msg)

	case contextMsg:
		return m.updateContext(msg)

	case stationClassificationResult:
		review := &m.Editor.Classification
		if review.Open && review.Request == msg.Request && review.Loading {
			review.Loading = false
			review.Draft = msg.Draft
			if msg.Err != nil {
				review.Status = msg.Err.Error()
			}
		}
		return m, nil
	case stationFeedImportMsg:
		return m.receiveStationFeedImport(msg), nil

	case stationDuplicateResults:
		if m.DuplicateReview.Open && m.DuplicateReview.Request == msg.Request {
			m.DuplicateReview.Cancel()
			m.DuplicateReview.Cancel = nil
			m.DuplicateReview.Groups = msg.Groups
			m.DuplicateReview.Group, m.DuplicateReview.Row = 0, 0
		}
		return m, nil

	case repairProbeMsg:
		return m.updateRepairProbe(msg), nil

	case discoveryResultsMsg:
		return m.updateDiscoveryResults(msg), nil
	case directoryMsg:
		return m.updateDirectoryResult(msg), nil
	case episodeCacheMsg:
		accepted := m.Podcasts.Open && m.Podcasts.New && m.Podcasts.Request == msg.Request && m.Podcasts.Cancel != nil
		next := m.updateEpisodeCache(msg)
		if accepted && next.Podcasts.DownloadCancel == nil {
			if items := next.autoPodcastDownloads(msg.Feeds); len(items) > 0 {
				return next.startInboxDownloads(items)
			}
		}
		return next, nil
	case batchRelinkResult:
		return m.receiveBatchRelink(msg), nil
	case localRelinkResult:
		return m.receiveLocalRelink(msg), nil
	case smartQueueResult:
		return m.receiveSmartQueue(msg), nil
	case showCalendarResult:
		m = m.receiveShowCalendar(msg)
		if view := m.ShowCalendar.Agenda; view != nil && !view.loading && msg.Request == m.ShowCalendar.Request {
			return m.loadUnifiedCalendar(false, "", time.Now())
		}
		return m, nil
	case followedRadioScheduleMsg:
		return m.receiveFollowedRadioShow(msg), nil
	case scheduleResult:
		return m.updateShowGuideResult(msg), nil
	case providerReport:
		return m.receiveProviderReport(msg), nil
	case episodeDownloadMsg:
		return m.receiveEpisodeDownload(msg), nil
	case podcastFeedMsg:
		accepted := m.Podcasts.Open && m.Podcasts.Request == msg.Request && m.Podcasts.Cancel != nil
		next := m.updatePodcastFeed(msg)
		if accepted && msg.Err == nil && next.Podcasts.DownloadCancel == nil {
			if items := next.autoPodcastDownloads(map[string]podcast.Feed{msg.Feed.URL: msg.Feed}); len(items) > 0 {
				return next.startInboxDownloads(items)
			}
		}
		return next, nil
	case chaptersMsg:
		return m.updateChapters(msg), nil
	case transcriptLibraryResult:
		return m.receiveTranscriptLibrary(msg), nil
	case transcriptMsg:
		return m.updateTranscript(msg), nil
	case libraryChangeResult:
		return m.receiveLibraryChanges(msg), nil
	case audiobookShelfResult:
		return m.receiveAudiobookShelf(msg), nil
	case libraryItemsMsg:
		return m.updateLibraryItems(msg), nil

	case relatedTracksMsg:
		if m.RelatedTracks.Open && m.RelatedTracks.RequestID == msg.RequestID {
			m.RelatedTracks.Loading = false
			m.RelatedTracks.Items = msg.Items
			m.RelatedTracks.Err = msg.Err
		}
		return m, nil

	}

	return m, nil
}

func (m model) View() string {
	if m.ASCIIVisualizer != nil {
		visual := *m.ASCIIVisualizer
		visual.enhancements = m.CommandMode == controls.ModeEnhancements
		return visual.View()
	}
	view := m.renderPresentation()
	if time.Now().Before(m.ShowCalendar.NoticeUntil) {
		return ui.AppendStatus(view, m.ShowCalendar.Notice, m.Width)
	}
	return view
}

func (m model) renderPresentation() string {
	if m.CatalogMaintenance.Open {
		return m.renderCatalogMaintenance()
	}
	if m.ListeningReport.Open {
		return m.renderListeningReport()
	}
	if m.RecordingConnections.Open {
		return m.renderRecordingConnections()
	}
	if m.AudiobookShelf.Open {
		return m.renderAudiobookShelf()
	}
	if m.TranscriptLibrary.Open {
		return m.renderTranscriptLibrary()
	}
	if m.BatchRelink.Open {
		return m.renderBatchRelink()
	}
	if m.RotationPreview {
		return m.renderRotationPreview()
	}
	if m.ProgrammingControls.Open {
		return m.renderProgrammingControls()
	}
	if m.DJSchedule.Open {
		return m.renderDJSchedule()
	}
	if m.ShowCalendar.Open {
		if m.ShowCalendar.Agenda != nil {
			return m.renderUnifiedCalendar(time.Now())
		}
		return m.renderShowCalendar()
	}
	if m.AudiobookParts.Open {
		return m.renderAudiobookParts()
	}
	if m.LocalRelink.Open {
		return m.renderLocalRelink()
	}
	if m.QueuePreflight.Open {
		return m.renderQueuePreflight()
	}
	if m.FollowedRadioShows.Open {
		return m.renderFollowedRadioShows()
	}
	if m.ListeningProfiles.Open {
		return m.renderListeningProfiles()
	}
	if m.VarietyOpen {
		return m.renderVariety()
	}
	if m.SmartQueues.Open {
		return m.renderSmartQueues()
	}
	if m.ShowGuide.Open {
		return m.renderShowGuide()
	}
	if m.AudioLevelOpen {
		return m.renderAudioLeveling()
	}
	if m.HomeLayoutEditor.Open {
		return m.renderHomeLayout()
	}
	if m.Palette.Open {
		return m.renderPalette()
	}
	if m.HelpOpen {
		return m.renderKeyHelp()
	}
	view := m.renderView()
	if m.MusicLinks.Open {
		return view
	}
	if m.StationPickerOpen || m.ListeningHistoryOpen || m.LibraryPicker.Open || m.MediaQueueOpen || m.SavedTracksOpen || (m.homeActive() && !m.FollowMode && m.CommandMode == controls.ModeNone) {
		if m.Height <= 0 || strings.Count(view, "\n")+1 < m.Height {
			view = ui.AppendStatus(view, "? keyboard help", m.Width)
		}
	}
	return view
}

func (m model) renderView() string {
	if m.StationCollections.Open {
		return m.renderStationCollections()
	}
	if m.NoteLibrary.Open {
		if m.PersonalNoteEditor.Library {
			return m.renderPersonalDJNote()
		}
		return m.renderDJNoteLibrary()
	}
	if m.Editor.Catalog != nil {
		return m.renderStationEditor()
	}
	if m.MusicLinks.Open {
		return m.renderMusicLinks()
	}
	if m.ProviderDiagnostics.Open {
		return m.renderProviderDiagnostics()
	}
	if m.DJSetRecaps.Open {
		return m.renderSetRecaps()
	}
	if m.DJStageEditor.Open {
		return m.renderDJStageEditor()
	}
	if m.DJSet.Open {
		return m.renderDJSet()
	}
	if m.FeedImport.Open {
		return m.renderStationFeedImport()
	}
	if m.Directory.Open {
		return m.renderStationDirectory()
	}
	if m.SavedMoments.Open {
		return m.renderSavedMoments()
	}
	if m.MediaBookmarks.Open {
		return m.renderMediaBookmarks()
	}
	if m.Chapters.Open {
		return m.renderChapters()
	}
	if m.Transcript.Open {
		return m.renderTranscript()
	}
	if m.SleepTimer.Open {
		return m.renderSleepTimer()
	}
	if m.ContinueListening.Open {
		return m.renderContinueListening()
	}
	if m.Podcasts.Open {
		return m.renderPodcasts()
	}
	if m.RelatedTracks.Open {
		return m.renderRelatedTracks()
	}
	if m.Discovery.Open {
		return m.renderDiscovery()
	}
	if m.TrackDetailsOpen {
		return m.renderTrackDetails()
	}
	if m.PinnedPickerOpen {
		return m.renderPinnedPicker()
	}

	if m.MoodPickerOpen {

		return m.withPinStatus(radio.MoodIntent(radio.MoodFamilies[m.MoodIndex]), ui.RenderMoodPicker(
			radio.MoodFamilies,
			m.MoodIndex,
			m.Width,
		))

	}

	if m.GenrePickerOpen {

		return ui.AppendStatus(ui.RenderGenrePicker(
			radio.Genres(),
			m.GenreIndex,
			m.Width,
		), m.PlaybackStatus, m.Width)

	}

	if m.VibePickerOpen {

		return m.withPinStatus(radio.VibeIntent(radio.Presets[m.VibeIndex]), ui.RenderVibePicker(
			radio.Presets,
			m.VibeIndex,
			m.Width,
		))

	}

	if m.ObservationHistoryOpen {

		if m.ObservationHistory == nil {

			return ui.RenderObservationHistory(
				nil,
				nil,
				nil,
				m.Width,
			)

		}

		return ui.RenderObservationHistory(
			m.ObservationHistory.Stations(),
			m.ObservationHistory.Playback(),
			m.ObservationHistory.Media(),
			m.Width,
		)

	}

	if m.PlaybackInspectorOpen {
		return m.renderPlaybackInspector()
	}

	if m.TrendsOpen {
		return m.renderListeningTrends()
	}
	if m.SavedTracksOpen && !m.LibraryPicker.Matches {
		return m.renderSavedTracks()
	}
	if m.StationReasonsOpen {
		return m.renderStationReasons()
	}
	if m.SessionSummariesOpen {
		return m.renderSessionSummaries()
	}
	if m.HistoryDetail != nil {
		return m.renderHistoryDetail()
	}
	if m.ListeningHistoryOpen {
		return m.renderListeningHistory()
	}

	if m.StationRepair.Catalog != nil {
		return m.renderStationRepair()
	}
	if m.StationHealthOpen {
		return m.renderStationHealth()
	}

	if m.StationPickerOpen {
		return m.renderStationPicker()
	}

	if m.LibraryPicker.Open {
		return m.renderLocalLibrary()
	}
	if m.MediaQueueOpen {
		return m.renderMediaQueue()
	}
	if m.YouTubePickerOpen {

		return ui.AppendStatus(ui.RenderYouTubePicker(
			youtubeItems(),
			m.YouTubeIndex,
			m.Width,
		), m.PlaybackStatus, m.Width)

	}

	if m.FollowMode {
		return m.renderFollowMode()
	}
	if m.PendingEntryID != 0 {
		return ui.RenderInfoList("LOADING", []string{m.PlaybackStatus}, m.Width, m.footerText())
	}
	if m.homeActive() {
		height := m.Height
		if height <= 0 {
			height = 24
		}
		if m.PlaybackStatus != "" {
			height--
		}
		view := ui.RenderIdle(m.homeLabels(), m.listeningEntries(), m.HomeIndex, m.Width, height, m.footerText())
		return ui.AppendStatus(view, m.PlaybackStatus, m.Width)
	}

	stationName := ""
	intentType := ""
	intentName := ""

	if m.ActiveIntent.Active() {
		intentType = string(m.ActiveIntent.Type)
		intentName = m.ActiveIntent.Name
	}
	if station, ok := m.CurrentStation(); ok {
		stationName = station.Name
	}

	if m.Height > 0 && m.Height <= 9 {
		return m.renderCompactNowPlaying(stationName)
	}
	view := ui.Render(
		m.playbackLyricsSong(),
		m.TrackContext,
		m.Width,
		m.OnAir,
		m.CurrentCue,
		m.playbackPosition(),
		m.NowPlaying,
		m.LastPlayback.Paused,
		m.LastPlayback.Muted,
		m.LastPlayback.Volume,
		m.LyricsState.String(),
		m.LyricsVisible,
		stationName,
		intentType,
		intentName,
		m.footerText(),
	)

	view = ui.AppendStatus(view, m.PlaybackStatus, m.Width)
	return m.appendDJNote(view)

}

func main() {
	if len(os.Args) == 1 || (os.Args[1] != "help" && os.Args[1] != "--help" && os.Args[1] != "-h") {
		exclusive := len(os.Args) == 4 && os.Args[1] == "migration-manifest" &&
			(os.Args[2] == "apply-reversible" || os.Args[2] == "rollback")
		unlock, err := lockProfileSession(exclusive)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer unlock()
	}
	if len(os.Args) > 1 {
		var err error
		switch os.Args[1] {
		case "help", "--help", "-h":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			writeCLIHelp(os.Stdout)
			return
		case "listening-recap":
			err = writeListeningRecap(os.Args[2:], os.Stdout)
		case "listening-drilldown":
			err = listeningDrilldown(os.Args[2:], os.Stdout)
		case "history-retention-preview":
			err = previewRetentionCLI(os.Args[2:], os.Stdout, time.Now())
		case "music-handoff":
			err = musicHandoffCLI(os.Args[2:], os.Stdin, os.Stdout)
		case "history-impact":
			err = reportHistoryDeletionImpact(os.Args[2:], os.Stdin, os.Stdout)
		case "history-import":
			err = importFilteredHistory(os.Args[2:], os.Stdin, os.Stdout)
		case "state-undo-saved-tracks":
			err = undoPortableSavedTracks(os.Args[2:], os.Stdin, os.Stdout)
		case "listening-context-export":
			if len(os.Args) < 3 {
				stationImportUsage()
			}
			err = exportListeningTimeCSV(os.Args[2], strings.Join(os.Args[3:], " "), os.Stdout, true)
		case "listening-time-export":
			if len(os.Args) < 3 {
				stationImportUsage()
			}
			err = exportListeningTime(os.Args[2], strings.Join(os.Args[3:], " "), os.Stdout)
		case "audiobook-migration-plan":
			if len(os.Args) != 5 {
				stationImportUsage()
			}
			err = saveAudiobookBookPlan(os.Args[2], os.Args[3], os.Args[4], os.Stdout)
		case "audiobook-migration-apply":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = applyAudiobookBookPlan(os.Args[2], os.Stdin, os.Stdout)
		case "queue-repair":
			apply := len(os.Args) == 4 && os.Args[3] == "--apply"
			if len(os.Args) != 3 && !apply {
				stationImportUsage()
			}
			var input io.Reader
			if apply {
				input = os.Stdin
			}
			err = repairNamedQueue(os.Args[2], input, os.Stdout)
		case "audiobook-passage":
			err = audiobookPassageCLI(os.Args[2:], os.Stdin, os.Stdout)
		case "audiobook-navigate":
			err = audiobookNavigate(os.Args[2:], os.Stdin, os.Stdout)
		case "audiobook-rehearse":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = rehearseAudiobookMigration(os.Args[2], os.Args[3], os.Stdout)
		case "audiobook-replacement":
			err = audiobookReplacement(os.Args[2:], os.Stdin, os.Stdout)
		case "queue-snapshot-select":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = selectiveQueueRestore(os.Args[2], os.Stdin, os.Stdout)
		case "queue-revisions":
			err = queueRevisionHistory(os.Args[2:], os.Stdout)
		case "queue-snapshots":
			err = manageNamedQueueSnapshots(os.Args[2:], os.Stdin, os.Stdout)
		case "moment-collection-play":
			if len(os.Args) < 3 || len(os.Args) > 4 || len(os.Args) == 4 && os.Args[3] != "--restart" {
				stationImportUsage()
			}
			err = playMomentCollection(os.Args[2], len(os.Args) == 4, os.Stdout)
		case "moment-collection":
			err = manageSavedMomentCollections(os.Args[2:], os.Stdout)
		case "publisher-import":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = importPublisherHomepage(os.Args[2], os.Stdin, os.Stdout)
		case "recording-connections":
			err = recordingConnectionsCLI(os.Args[2:], os.Stdin, os.Stdout)
		case "station-recordings":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			sink := observation.OpenUserListeningSink()
			err = sink.Err()
			if err == nil {
				var listens []observation.RadioTrackListen
				for _, listen := range sink.RadioListens() {
					if listen.StationID == os.Args[2] {
						listens = append(listens, listen)
					}
				}
				_, err = reportQualifiedRecordings(listens, time.Now(), 30*24*time.Hour, os.Stdout)
			}
		case "podcast-episode-aliases":
			err = inspectEpisodeAliases(os.Args[2:], os.Stdin, os.Stdout)
		case "podcast-episode-identities":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = reviewPodcastEpisodeIDs(os.Args[2], os.Stdin, os.Stdout)
		case "podcast-feed-move":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = movePodcastFeed(os.Args[2], os.Args[3], os.Stdin, os.Stdout)
		case "podcast-episode-speed":
			if len(os.Args) != 5 {
				stationImportUsage()
			}
			var speed float64
			if os.Args[4] != "reset" {
				speed, err = strconv.ParseFloat(os.Args[4], 64)
				if err == nil && speed == 0 {
					err = fmt.Errorf("use reset to clear an episode override")
				}
			}
			if err == nil {
				err = setPodcastEpisodeSpeed(os.Args[2], os.Args[3], speed)
			}
		case "playback-incidents":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = exportPlaybackIncidents(os.Stdout)
		case "station-maintenance":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = reportStationMaintenance(os.Stdout, time.Now())
		case "station-maintenance-audit":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err = runStationMaintenanceAudit(ctx, os.Stdout, time.Now())
			cancel()
		case "station-endpoint-risks":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = reportStationEndpointRisks(os.Stdout)
		case "endpoint-trends":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = reportEndpointTrends(os.Args[2], os.Stdout, time.Now())
		case "station-dry-run":
			if len(os.Args) < 3 {
				stationImportUsage()
			}
			err = stationSelectionDryRun(os.Args[2], os.Args[3:], os.Stdout)
		case "station-calendar-retire":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = retireStationCalendar(os.Args[2], os.Stdin, os.Stdout)
		case "set-compare":
			err = compareSavedSets(os.Args[2:], os.Stdout)
		case "station-calendar-import":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = importStationCalendar(os.Args[2], os.Args[3], os.Stdin, os.Stdout)

		case "followed-show-changes":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = reportFollowedScheduleChanges(os.Stdout, time.Now())
		case "schedule-rehearsal":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = rehearseScheduleWeek(os.Stdout, time.Now().Local())
		case "set-simulate":
			if len(os.Args) != 4 && len(os.Args) != 5 {
				stationImportUsage()
			}
			at := time.Now()
			if len(os.Args) == 5 {
				at, err = time.Parse(time.RFC3339, os.Args[4])
				if err != nil {
					break
				}
			}
			err = simulateSavedSet(os.Args[2], os.Args[3], os.Stdout, at)

		case "set-comparison":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = compareDJSetRecap(os.Args[2], os.Stdout)
		case "set-rehearsal":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = rehearseSavedDJSet(os.Args[2], os.Stdout)
		case "calendar-export":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = exportFollowedCalendar(os.Args[2])
		case "schedule-audit":
			structured := len(os.Args) == 3 && os.Args[2] == "--json"
			if len(os.Args) != 2 && !structured {
				stationImportUsage()
			}
			err = printScheduleAudit(structured, os.Stdout)
		case "remote-library-refresh":
			err = refreshRemoteLibraryCommand(os.Args[2:], os.Stdout)
		case "library-editions":
			err = browseLibraryEditions(os.Args[2:], os.Stdout)
		case "library-reindex":
			if len(os.Args) != 3 && (len(os.Args) != 4 || os.Args[3] != "--apply") {
				stationImportUsage()
			}
			var report ReindexReport
			report, err = ReindexLibraryRoot(context.Background(), os.Args[2], len(os.Args) == 4)
			if err == nil {
				fmt.Printf("%d added · %d changed · %d removed · %d unchanged\n", report.Added, report.Changed, report.Removed, report.Unchanged)
			}
		case "offline-jobs":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = listOfflineJobs(os.Stdout)
		case "offline-job-discard":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = discardOfflineJob(os.Args[2], os.Stdin, os.Stdout)
		case "offline-schedule":
			if len(os.Args) != 5 {
				stationImportUsage()
			}
			err = scheduleOfflineEpisode(os.Args[2], os.Args[3], os.Args[4], os.Stdout)
		case "offline-pack-pending", "offline-pack-resume":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = resumeOfflinePack(os.Args[1] == "offline-pack-resume", os.Stdout, time.Now())
		case "offline-pack-stage":
			if len(os.Args) < 5 {
				stationImportUsage()
			}
			err = planOrStageOfflinePack(os.Args[2], os.Args[3:], os.Stdin, os.Stdout, time.Now())
		case "offline-show-limit":
			err = manageOfflineShowLimit(os.Args[2:], os.Stdout)
		case "offline-packs":
			err = manageStagedOfflinePacks(os.Args[2:], os.Stdin, os.Stdout, time.Now())
		case "offline-pack":
			args := os.Args[2:]
			var input io.Reader
			if len(args) > 0 && args[0] == "--apply" {
				input = os.Stdin
				args = args[1:]
			}
			err = planOfflinePack(args, input, os.Stdout, time.Now())
		case "offline-repair":
			if len(os.Args) < 3 || len(os.Args) > 4 {
				stationImportUsage()
			}
			action := ""
			if len(os.Args) == 4 {
				action = os.Args[3]
			}
			err = repairOfflineEpisode(os.Args[2], action, os.Stdin, os.Stdout)
		case "offline-run":
			err = runScheduledOfflineJobs(os.Args[2:], os.Stdout)
		case "offline-resume":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			var ctx context.Context
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.Background(), 15*time.Minute)
			err = resumeOfflineJob(ctx, os.Args[2])
			cancel()
		case "offline-verify":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = verifyOfflineDownloads(os.Stdout)
		case "offline-migration":
			err = offlineMigrationCLI(os.Args[2:], os.Stdin, os.Stdout)
		case "offline-recover":
			err = recoverOfflineDownload(os.Args[2:], os.Stdin, os.Stdout)
		case "offline-audit":
			structured := len(os.Args) == 3 && os.Args[2] == "--json"
			if len(os.Args) != 2 && !structured {
				stationImportUsage()
			}
			err = auditOfflineDownloads(structured, os.Stdout)
		case "transcript-drift":
			err = reportTranscriptDrift(context.Background(), os.Args[2:], os.Stdout)
		case "transcript-cache":
			err = cachePublisherTranscripts(context.Background(), os.Args[2:], os.Stdout)
		case "transcript-edition":
			err = reviewTranscriptEdition(os.Args[2:], os.Stdin, os.Stdout)
		case "transcript-list":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = listOfflineTranscripts(os.Stdout)
		case "transcript-export":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = exportOfflineTranscript(os.Args[2], os.Args[3], os.Stdout)
		case "transcript-import":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = importLocalTranscript(os.Args[2], os.Args[3], os.Stdin, os.Stdout)
		case "transcript-plan":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = planTranscriptReview(os.Args[2], os.Args[3], os.Stdout)
		case "transcript-plan-apply":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = applyTranscriptReviewPlan(os.Args[2], os.Stdin, os.Stdout)
		case "transcript-collect":
			if len(os.Args) < 4 {
				stationImportUsage()
			}
			err = showTranscriptCollection(os.Args[2], os.Args[3:], os.Stdin, os.Stdout)
		case "transcript-compare":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = compareTranscriptEditions(os.Args[2], os.Stdout)
		case "transcript-search":
			err = searchOfflineTranscripts(os.Args[2:], os.Stdout)
		case "transcript-review":
			if len(os.Args) < 3 || len(os.Args) > 4 || (len(os.Args) == 4 && os.Args[3] != "--apply") {
				stationImportUsage()
			}
			var input io.Reader
			if len(os.Args) == 4 {
				input = os.Stdin
			}
			err = reviewOfflineTranscript(os.Args[2], input, os.Stdout, true)
		case "transcript-refresh":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = refreshOfflineTranscript(os.Args[2], os.Stdout)
		case "lyric-triage":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = writeLyricTriage(os.Stdout, time.Now())
		case "lyric-retry":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = clearLyricMisses(os.Args[2], os.Args[3], os.Stdout)
		case "station-backup-metadata":
			if len(os.Args) == 3 {
				err = checkBackupMetadata(os.Args[2], os.Stdout)
			} else {
				err = reviewBackupEvidence(os.Args[2:], os.Stdin, os.Stdout, time.Now())
			}
		case "saved-station-changes":
			record := len(os.Args) == 3 && os.Args[2] == "--baseline"
			if len(os.Args) != 2 && !record {
				stationImportUsage()
			}
			err = savedStationChanges(record, os.Stdout)
		case "show-agenda-export":
			err = exportShowAgenda(os.Args[2:], time.Now())
		case "ascii-video":
			err = playASCIIVideo(context.Background(), os.Args[2:])
		case "audio-output":
			err = managePlaybackOutput(os.Args[2:], os.Stdout)
		case "show-agenda":
			err = renderShowAgenda(os.Args[2:], os.Stdout, time.Now())
		case "agenda-next":
			err = showAgendaNext(os.Args[2:], os.Stdout, time.Now())
		case "blind-blocks":
			err = manageBlindBlocks(os.Args[2:], os.Stdin, os.Stdout, time.Now())
		case "agenda-radio":
			err = agendaRadioCLI(context.Background(), os.Args[2:], os.Stdout, time.Now())
		case "agenda-override":
			err = reviewAgendaOverride(os.Args[2:], os.Stdin, os.Stdout)
		case "agenda-alerts":
			err = agendaAlerts(os.Args[2:], os.Stdout, time.Now())
		case "agenda-youtube":
			if len(os.Args) == 3 && os.Args[2] == "refresh" {
				err = refreshAgendaYouTube(time.Now())
			} else {
				err = manageAgendaYouTube(os.Args[2:], os.Stdin, os.Stdout)
			}
		case "broadcast-rehearse-live":
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			err = rehearseLiveRundown(ctx, os.Args[2:], os.Stdin, os.Stdout)
			cancel()
		case "broadcast-live":
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			err = broadcastLive(ctx, os.Args[2:], os.Stdin, os.Stdout)
			cancel()
		case "broadcast-arm", "broadcast-run":
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			if os.Args[1] == "broadcast-arm" {
				err = armBroadcast(ctx, os.Args[2:], os.Stdin, os.Stdout, time.Now())
			} else {
				err = runBroadcastScheduler(ctx, os.Args[2:], os.Stdout, os.Stderr)
			}
			cancel()
		case "broadcast-schedule":
			if len(os.Args) == 2 {
				err = listBroadcastSchedule(os.Stdout)
			} else {
				err = cancelBroadcastSchedule(os.Args[2:], os.Stdin, os.Stdout)
			}
		case "broadcast-plan":
			err = saveBroadcastPlan(os.Args[2:], os.Stdin, os.Stdout)
		case "broadcast-listing":
			err = writePublicBroadcastListing(os.Args[2:], os.Stdout, time.Now())
		case "broadcast-preflight":
			err = broadcastPreflight(context.Background(), os.Args[2:], os.Stdout)
		case "broadcast-destination", "broadcast-send":
			expected := 3
			if os.Args[1] == "broadcast-send" {
				expected++
			}
			if len(os.Args) != expected {
				stationImportUsage()
			}
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			err = publishPrerecordedBroadcast(ctx, os.Args[2:], os.Stdin, os.Stdout)
			cancel()
		case "broadcast-rehearse":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			err = rehearseBroadcast(ctx, os.Args[2], os.Args[3], os.Stdout)
			cancel()
		case "broadcast-review":
			err = reviewAiring(os.Args[2:], os.Stdin, os.Stdout)
		case "broadcast-template":
			err = reviewBroadcastTemplate(context.Background(), os.Args[2:], os.Stdin, os.Stdout)
		case "broadcast-rundown":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = planBroadcastRundown(os.Args[2], os.Stdout)
		case "schedule-overrides":
			err = manageDJScheduleOverrides(os.Args[2:], os.Stdin, os.Stdout, time.Now())
		case "schedule-once":
			err = reviewDJScheduleOnce(os.Args[2:], os.Stdin, os.Stdout, time.Now())
		case "lyric-trace":
			if len(os.Args) < 3 || len(os.Args) > 4 {
				stationImportUsage()
			}
			err = reportLyricTraces(os.Args[2:], os.Stdout)
		case "radio-publisher-check":
			err = checkRadioPublisher(os.Args[2:], os.Stdout)
		case "lyric-calibration-export", "lyric-calibration-import":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			var input io.Reader
			if os.Args[1] == "lyric-calibration-import" {
				input = os.Stdin
			}
			err = transferCalibration(os.Args[2], input, os.Stdout)
		case "lrc-repair":
			err = reviewLRCLine(os.Args[2:], os.Stdin, os.Stdout)
		case "lrc-audit":
			err = auditLyricFolders(os.Args[2:], os.Stdout)
		case "lyric-coverage-prune":
			err = manageLyricCoveragePrivacy(os.Args[2:], os.Stdin, os.Stdout)
		case "listening-editions-export", "listening-editions-import":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			var input io.Reader
			if os.Args[1] == "listening-editions-import" {
				input = os.Stdin
			}
			err = transferListeningEditions(os.Args[2], input, os.Stdout)
		case "state-check":
			strict := len(os.Args) == 3 && os.Args[2] == "--strict"
			if len(os.Args) != 2 && !strict {
				stationImportUsage()
			}
			err = reportStateConsistency(os.Stdout, strict)
		case "lyric-coverage":
			if len(os.Args) > 2 && os.Args[2] == "compare" {
				err = compareLyricCoverage(os.Args[3:], os.Stdout)
				break
			}
			if len(os.Args) > 3 {
				stationImportUsage()
			}
			err = writeLyricCoverage(strings.Join(os.Args[2:], ""), os.Stdout, time.Now())
		case "lyric-record":
			err = manageRecordingLyricChoice(os.Args[2:], os.Stdin, os.Stdout)
		case "lyric-shift":
			err = manageRecordingLyricOffsets(os.Args[2:], os.Stdout)
		case "radio-lyric-calibrate":
			err = runRadioCalibration(os.Args[2:], os.Stdin, os.Stdout, time.Now())
		case "radio-lyric-offset":
			err = manageRadioLyricOffsets(os.Args[2:], os.Stdout)
		case "credential-sources":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			reportCredentialSources(os.Stdout)
		case "credential-remove":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = removeProviderCredential(os.Args[2], os.Stdin, os.Stdout)
		case "credential-store":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = storeProviderCredential(os.Args[2], os.Stdin, os.Stdout)
		case "review-media-url":
			trustedOrigin := ""
			if len(os.Args) == 5 && os.Args[3] == "--trust-origin" {
				trustedOrigin = os.Args[4]
			} else if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = runMediaURLReview(os.Args[2], trustedOrigin, os.Stdout)
		case "cache":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = reportContextCache(os.Stdout)
		case "cache-clear":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = clearContextCache(os.Args[2], os.Stdin, os.Stdout)
		case "pack-export":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = exportListeningPack(os.Args[2], os.Args[3])
		case "catalog-conflicts":
			err = reviewCatalogConflicts(os.Args[2:], os.Stdin, os.Stdout)
		case "catalog-evidence-status":
			err = reportCatalogEvidence(os.Args[2:], os.Stdout)
		case "catalog-evidence-rereview":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = rereviewCatalogEvidencePlan(os.Args[2], os.Args[3], os.Stdout)
		case "catalog-evidence-apply":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = applyCatalogEvidencePlan(os.Args[2], os.Stdin, os.Stdout)
		case "catalog-evidence":
			err = reviewBatchStationEvidence(os.Args[2:], os.Stdin, os.Stdout)
		case "directory-coverage", "collection-export":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			if os.Args[1] == "directory-coverage" {
				err = directoryCoverage(os.Args[2], os.Args[3], os.Stdout)
			} else {
				err = exportStationCollection(os.Args[2], os.Args[3])
			}
		case "collection-import":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = importStationCollection(os.Args[2], os.Stdin, os.Stdout)
		case "set-stage":
			if len(os.Args) != 6 {
				stationImportUsage()
			}
			err = configureSetStage(os.Args[2], os.Args[3], os.Args[4], os.Args[5])
		case "setup", "recovery-list":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			if os.Args[1] == "setup" {
				err = setup(os.Stdin, os.Stdout)
			} else {
				err = listRecovery(os.Stdout)
			}
		case "recovery-rehearse":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = rehearseRecovery(os.Args[2], os.Stdout)
		case "recovery-preview", "recovery-restore":
			if len(os.Args) < 3 {
				stationImportUsage()
			}
			var input io.Reader
			if os.Args[1] == "recovery-restore" {
				input = os.Stdin
			}
			err = restoreRecovery(os.Args[2], input, os.Stdout, os.Args[3:]...)
		case "doctor":
			structured := len(os.Args) == 3 && os.Args[2] == "--json"
			if len(os.Args) != 2 && !structured {
				stationImportUsage()
			}
			err = doctor(os.Stdout, structured)
		case "station-discovery-trial":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			err = updateStationTrial(os.Args[2], os.Args[3], os.Stdout)
		case "station-discovery-digest":
			if len(os.Args) == 4 && os.Args[2] == "--show" {
				err = showStationDiscoveryEvidence(os.Args[3], os.Stdout)
				break
			}
			if len(os.Args) == 4 && os.Args[2] == "--save" {
				err = reviewStationDigest(os.Args[3], os.Stdin, os.Stdout, time.Now())
				break
			}
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = stationDiscoveryDigest(os.Stdout, time.Now())
		case "dj-note-citation-audit":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = auditDJNoteCitations(os.Args[2], os.Stdout)
		case "dj-note-popup-preview":
			err = previewDJNotePopups(os.Args[2:], os.Stdout)
		case "dj-note-edition-history":
			err = reviewDJEditionRevision(os.Args[2:], os.Stdin, os.Stdout)
		case "dj-note-edition-review":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = reviewDJEdition(os.Args[2], os.Stdin, os.Stdout)
		case "dj-note-review":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = reviewDJNote(os.Args[2], os.Stdin, os.Stdout)
		case "dj-note-candidates":
			research := len(os.Args) == 3 && os.Args[2] == "--research"
			if len(os.Args) != 2 && !research {
				stationImportUsage()
			}
			err = reportDJNoteCandidates(os.Stdout, research)
		case "station-provenance":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			var catalog *radio.Catalog
			catalog, err = radio.OpenUserCatalog()
			if err == nil {
				err = printStationProvenanceAudit(catalog, os.Args[2], os.Stdout)
			}
		case "catalog-history":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = reviewCatalogHistory(os.Stdin, os.Stdout)
		case "catalog-undo":
			if len(os.Args) != 2 {
				stationImportUsage()
			}
			err = undoStationCatalog(os.Stdin, os.Stdout)
		case "catalog-export":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = exportCatalog(os.Args[2])
		case "catalog-import":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = importCatalog(os.Args[2], os.Stdin, os.Stdout)
		case "migration-manifest":
			err = migrationManifestCLI(os.Args[2:], os.Stdout)
		case "state-export":
			if len(os.Args) != 3 && !(len(os.Args) == 4 && os.Args[3] == "--podcast-rules") {
				stationImportUsage()
			}
			err = exportState(os.Args[2], len(os.Args) == 4)
		case "state-preview", "state-import":
			if len(os.Args) != 3 && !(len(os.Args) == 5 && os.Args[3] == "--map") {
				stationImportUsage()
			}
			if len(os.Args) == 5 {
				err = importState(os.Args[2], stateImportInput(os.Args[1]), os.Stdout, os.Args[4])
			} else {
				err = importState(os.Args[2], stateImportInput(os.Args[1]), os.Stdout)
			}
		case "opml-export":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = exportOPML(os.Args[2])
		case "opml-import":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = importOPML(os.Args[2], os.Stdin, os.Stdout)
		case "import-m3u":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = importStations(os.Args[2], os.Stdin, os.Stdout)
		case "import-station":
			if len(os.Args) != 3 && len(os.Args) != 4 {
				stationImportUsage()
			}
			if len(os.Args) == 4 {
				err = importStationWithHomepage(os.Args[2], os.Args[3], os.Stdin, os.Stdout)
			} else {
				err = importStation(os.Args[2], os.Stdin, os.Stdout)
			}
		case "audit-stations":
			if len(os.Args) > 4 {
				stationImportUsage()
			}
			id := ""
			if len(os.Args) == 3 {
				id = os.Args[2]
			}
			audio := len(os.Args) == 4 && os.Args[2] == "--audio"
			if len(os.Args) == 4 && !audio {
				stationImportUsage()
			}
			if audio {
				id = os.Args[3]
			}
			if id == "--audio" {
				stationImportUsage()
			}
			err = auditStationCatalog(id, os.Stdout, audio)
		case "find-station":
			directory, args := "radio-browser", os.Args[2:]
			if len(args) == 4 && args[0] == "--directory" {
				directory, args = args[1], args[2:]
			}
			if len(args) != 2 {
				stationImportUsage()
			}
			err = findStation(directory, args[0], args[1], os.Stdin, os.Stdout)
		case "queue-import-review":
			err = queueImportPreflight(os.Args[2:], os.Stdin, os.Stdout)
		case "queue-import-m3u8", "queue-export-m3u8":
			if len(os.Args) != 4 {
				stationImportUsage()
			}
			if os.Args[1] == "queue-import-m3u8" {
				err = importQueuePlaylist(os.Args[2], os.Args[3], os.Stdin, os.Stdout)
			} else {
				err = exportQueuePlaylist(os.Args[2], os.Args[3], os.Stdout)
			}
		case "refresh-m3u":
			if len(os.Args) != 3 {
				stationImportUsage()
			}
			err = refreshStations(os.Args[2], os.Stdin, os.Stdout)
		default:
			stationImportUsage()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	catalog, catalogErr := radio.OpenUserCatalog()
	catalogStatus := ""
	if catalogErr != nil {
		catalogStatus = "Station catalog: " + catalogErr.Error()
	} else {
		radio.Stations = catalog.Stations()
	}

	if err := saveRecovery("startup"); err != nil {
		catalogStatus = appendPlaybackStatus(catalogStatus, "Recovery snapshot: "+safeDiagnostic(err.Error()))
	}

	if err := runDJ(catalogStatus); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func stationImportUsage() {
	writeCLIHelp(os.Stderr)
	os.Exit(2)
}

func writeCLIHelp(out io.Writer) {
	fmt.Fprint(out, `Run dj with no arguments to open the player.

Setup and diagnostics
  dj setup
  dj doctor [--json]
  dj credential-store PROVIDER
  dj credential-remove PROVIDER
  dj cache
  dj cache-clear PROVIDER
  dj help

Recovery and portability
  dj recovery-list
  dj recovery-rehearse SNAPSHOT
  dj recovery-preview SNAPSHOT [FILE...]
  dj recovery-restore SNAPSHOT [FILE...]
  dj state-export FILE [--podcast-rules]
  dj migration-manifest export|preview|apply|resume|apply-reversible|rollback DIR
  dj state-preview FILE [--map FILE]
  dj state-import FILE [--map FILE]
  dj pack-export SET FILE
  dj collection-export NAME FILE
  dj collection-import FILE
  dj queue-import-review FILE NAME [SUBSTITUTIONS.json] [--apply]
  dj queue-import-m3u8 FILE NAME
  dj queue-export-m3u8 NAME FILE

Radio and catalog
  dj find-station [--directory DIRECTORY] FIELD QUERY
  dj import-station URL [HOMEPAGE]
  dj import-m3u FILE
  dj refresh-m3u FILE_OR_URL
  dj audit-stations [STATION_ID]
  dj audit-stations --audio STATION_ID
  dj review-media-url URL [--trust-origin ORIGIN]
  dj catalog-evidence [--plan FILE] STATION_ID...
  dj catalog-evidence-apply FILE
  dj catalog-evidence-rereview ORIGINAL NEW_FILE
  dj station-maintenance-audit
  dj station-endpoint-risks
  dj station-maintenance
  dj catalog-conflicts STATION_ID SOURCES.json
  dj catalog-evidence-status [STATION_ID...]
  dj directory-coverage FIELD QUERY
  dj catalog-export FILE
  dj catalog-import FILE
  dj catalog-history
  dj catalog-undo

Programming and listening
  dj set-stage NAME STAGE queue|smart|radio|show SOURCE
  dj schedule-audit [--json]
  dj calendar-export FILE
  dj endpoint-trends STATION_ID
  dj audiobook-rehearse OLD_PART_ID NEW_PART_ID
  dj audiobook-migration-plan OLD_PART_ID NEW_PART_ID FILE
  dj audiobook-migration-apply FILE
  dj queue-repair NAME [--apply]
  dj audiobook-replacement list
  dj audiobook-replacement OLD_ID NEW_ID [--apply]
  dj queue-snapshot-select SNAPSHOT
  dj queue-revisions NAME [BEFORE AFTER]
  dj queue-snapshots [--diff] [SNAPSHOT]
  dj playback-incidents
  dj credential-sources
  dj station-recordings STATION_ID
  dj station-provenance STATION_ID
  dj publisher-import HOMEPAGE
  dj moment-collection-play NAME [--restart]
  dj moment-collection list|moments|show NAME|save NAME MOMENT_ID...
  dj podcast-episode-speed FEED_URL EPISODE_ID SPEED|reset
  dj podcast-feed-move OLD_FEED_URL NEW_FEED_URL
  dj podcast-episode-identities FEED_URL
  dj podcast-episode-aliases FEED_URL [--undo NEW_GUID]
  dj set-rehearsal NAME
  dj set-comparison NAME
  dj set-simulate NAME SEED [RFC3339_START]
  dj station-dry-run VIBE [EXCLUDED_STATION_ID...]
  dj schedule-rehearsal
  dj followed-show-changes
  dj station-calendar-import STATION_ID FILE
  dj station-calendar-retire STATION_ID
  dj set-compare FIRST SECOND SEED RFC3339_START
  dj library-editions local|jellyfin|navidrome|all QUERY [--library ID]
  dj music-handoff [preview|save|open URL | import FILE | group [NAME [ORDERED_LINKS.txt]]]
  dj audiobook-navigate PART_ID [position DURATION | chapter NUMBER] [--apply]
  dj audiobook-passage [save NAME PART_ID START END | play NAME [--restart]]
  dj recording-connections MUSICBRAINZ_ID [--remote] [--open NUMBER]
  dj library-reindex ROOT [--apply]
  dj remote-library-refresh jellyfin|navidrome [LIBRARY_ID] [--apply] [--skip-unchanged]
  dj offline-verify
  dj offline-jobs
  dj offline-resume JOB_ID
  dj offline-schedule FEED_URL EPISODE_ID RFC3339_TIME
  dj offline-pack-stage NAME FEED_URL EPISODE_ID...
  dj offline-show-limit FEED_URL [MIB]
  dj offline-packs [pause|resume|run NAME | move NAME POSITION]
  dj offline-pack-pending
  dj offline-pack-resume
  dj offline-pack [--apply] FEED_URL EPISODE_ID...
  dj offline-repair ID [verify|metadata|redownload]
  dj offline-run [--preview] [LIMIT]
  dj offline-job-discard JOB_ID
  dj listening-time-export FILE [FILTER...]
  dj listening-context-export FILE [FILTER...]
  dj listening-recap FROM TO [PLAYLIST]
  dj history-impact FROM TO all|station|media|track [--apply]
  dj history-retention-preview [STATION_DAYS MEDIA_DAYS TRACK_DAYS]
  dj listening-drilldown FROM TO [station:ID|source:KIND|session:ID]
  dj history-import JOURNAL FROM TO station,media,track
  dj state-undo-saved-tracks IMPORT_ID
  dj radio-lyric-offset [STATION_ID MILLISECONDS|reset]
  dj lyric-shift [MUSICBRAINZ_RECORDING_ID MILLISECONDS|reset]
  dj lyric-retry ARTIST TITLE
  dj lyric-record MUSICBRAINZ_RECORDING_ID LRCLIB_ID|reset
  dj radio-publisher-check STATION_ID ARTIST TITLE
  dj lrc-audit [FOLDER...]
  dj lrc-repair INPUT LINE REPLACEMENT [OUTPUT]
  dj lyric-calibration-export FILE
  dj lyric-calibration-import FILE
  dj state-check [--strict]
  dj listening-editions-export FILE
  dj listening-editions-import FILE
  dj lyric-coverage-prune FROM TO [STATION_ID] [--apply]
  dj lyric-coverage-prune keep DAYS [--apply]
  dj lyric-triage
  dj lyric-trace TRACE.jsonl [COMPARISON.jsonl]
  dj lyric-coverage [STATION_ID]
  dj lyric-coverage compare FROM TO FROM TO [STATION_ID]
  dj radio-lyric-calibrate arm STATION_ID [--multi]
  dj radio-lyric-calibrate review|apply
  dj radio-lyric-calibrate mark CUE_MILLISECONDS
  dj radio-lyric-calibrate list STATION_ID
  dj radio-lyric-calibrate compare STATION_ID FIRST SECOND
  dj radio-lyric-calibrate preview|set STATION_ID ENDPOINT MILLISECONDS
  dj radio-lyric-calibrate reset STATION_ID ENDPOINT
  dj radio-lyric-calibrate drift STATION_ID ENDPOINT
  dj radio-lyric-calibrate history STATION_ID ENDPOINT
  dj radio-lyric-calibrate undo STATION_ID ENDPOINT CHANGE
  dj dj-note-candidates [--research]
  dj dj-note-review RECORDING_ID
  dj dj-note-edition-review FILE
  dj dj-note-citation-audit RECORDING_ID
  dj dj-note-popup-preview RECORDING_ID LENGTH_SECONDS [SEED]
  dj dj-note-edition-history [REVISION [--restore]]
  dj station-discovery-trial STATION_ID tried|keep|dismiss|clear
  dj station-discovery-digest [--save NAME | --show NAME]
  dj station-backup-metadata STATION_ID [--review ENDPOINT FILE.json]
  dj saved-station-changes [--baseline]
  dj ascii-video --demo | [--loop] FILE_OR_FOLDER | --open YOUTUBE_URL
  dj show-agenda [DATE [day|week|month [radio|youtube|broadcast]]] [--search QUERY] [--series SERIES]
  dj agenda-override cancel|clear ID
  dj agenda-override move ID START END
  dj agenda-alerts [set SERIES MINUTES]
  dj agenda-radio refresh|details STATION_ID
  dj agenda-next [DATE [day|week|month]]
  dj blind-blocks [preview | add FILE.json | remove NUMBER]
  dj agenda-youtube save URL START END TITLE [HOST]
  dj agenda-youtube open|remove VIDEO_ID
  dj agenda-youtube refresh
  dj show-agenda-export FILE.ics [DATE [day|week|month [radio|youtube|broadcast]]] [--series SERIES]
  dj broadcast-plan NAME RFC3339 RUNDOWN.json
  dj broadcast-arm NAME DESTINATION.json [--weekly ZONE COUNT]
  dj broadcast-schedule [cancel NAME]
  dj broadcast-run [--watch]
  dj broadcast-rundown FILE.json
  dj broadcast-preflight DESTINATION.json [--connect]
  dj broadcast-listing [PUBLIC_LISTEN_URL]
  dj broadcast-template INPUT OUTPUT [--measure] [SEGMENT_NUMBERS...]
  dj broadcast-review AIRING.wav RUNDOWN.json
  dj broadcast-review AIRING.wav --clip START END OUTPUT.wav
  dj broadcast-rehearse RUNDOWN.json OUTPUT.wav
  dj broadcast-destination DESTINATION.json
  dj broadcast-send DESTINATION.json RUNDOWN.json
  dj broadcast-rehearse-live OUTPUT.wav --rundown FILE.json [--cue-device MPV_DEVICE] [--mic-check MICROPHONE]
  dj broadcast-live DESTINATION.json MICROPHONE [--rundown FILE.json] [--cue-device MPV_DEVICE] [--record OUTPUT.wav]
  dj schedule-overrides list
  dj schedule-overrides undo skip|once NAME RFC3339
  dj schedule-once SET skip|RFC3339 [REPLACEMENT_SET]

Podcasts
  dj offline-audit [--json]
  dj offline-recover ID [--apply EXPECTED_SHA256]
  dj offline-migration export DIR ID...
  dj offline-migration preview|import DIR
  dj audio-output [set DEVICE|reset]
  dj transcript-list
  dj transcript-export EPISODE FILE
  dj transcript-refresh EPISODE
  dj transcript-review EPISODE [--apply]
  dj transcript-import EPISODE FILE
  dj transcript-plan EPISODE FILE
  dj transcript-plan-apply FILE
  dj transcript-collect NAME QUERY...
  dj transcript-compare EPISODE
  dj transcript-drift FEED_URL EPISODE_ID
  dj transcript-cache FEED_URL [EPISODE_ID...]
  dj transcript-edition FEED_URL EPISODE_ID [OFFSET_SECONDS [START=OFFSET ...]]
  dj transcript-search [show:NAME] [speaker:NAME] PHRASE
  dj opml-import FILE
  dj opml-export FILE
`)
}

func runDJ(catalogStatus string) error {
	shortcuts, err := readShortcuts()
	if err != nil {
		catalogStatus = appendPlaybackStatus(catalogStatus, "Shortcuts: "+safeDiagnostic(err.Error()))
	}

	socketDir, err := os.MkdirTemp("", "dj-mpv-")
	if err != nil {
		return err
	}
	defer os.Remove(socketDir)
	mpvSocketPath := filepath.Join(socketDir, "ipc")

	lastFMAPIKey := providerCredential("lastfm")

	musicBrainzClient := musicbrainz.NewClient(
		djMusicBrainzUserAgent,
	)

	musicBrainzEnricher := musicbrainz.NewEnricher(
		musicBrainzClient,
	)

	musicBrainzContextProvider :=
		musicbrainz.NewContextProvider(
			musicBrainzClient,
		)

	enrichmentStore := metadata.NewEnrichmentStore()

	enrichmentService := enrichment.NewService(
		enrichmentStore,
		musicBrainzEnricher,
	)

	var discoverer source.Discoverer
	var contextProviders []trackcontext.Provider
	artistProfiles := musicbrainz.NewArtistContextProvider(musicBrainzClient)

	contextProviders = append(
		contextProviders,
		diskContextProvider{"musicbrainz", musicBrainzContextProvider},
		diskContextProvider{"musicbrainz-artists", artistProfiles},
	)

	if lastFMAPIKey != "" {

		lastFMClient := lastfm.NewClient(
			lastFMAPIKey,
		)

		discoverer = lastfm.NewDiscoverer(lastFMClient)

		lastFMContextProvider :=
			lastfm.NewContextProvider(
				lastFMClient,
			)

		contextProviders = append(
			contextProviders,
			diskContextProvider{"lastfm", lastFMContextProvider},
		)

	}

	contextService := trackcontext.NewService(
		contextProviders...,
	)

	observationSink :=
		observation.OpenUserListeningSink()
	retentionErr := applyAutomaticRetention(observationSink)
	observationSink.SessionID = time.Now().UTC().Format(time.RFC3339Nano)

	observationRecorder :=
		observation.NewRecorder()

	observationService :=
		observation.NewService(
			observationRecorder,
			observationSink,
		)

	mpvProcess := mpv.NewProcess(
		mpvSocketPath,
	)

	if err := mpvProcess.Start(); err != nil {
		return fmt.Errorf("start mpv: %w", err)
	}
	defer func() {
		if err := mpvProcess.Stop(); err != nil {
			fmt.Fprintln(os.Stderr, "Stop mpv:", err)
		}
	}()
	if err := mpvProcess.WaitReady(); err != nil {
		return fmt.Errorf("wait for mpv: %w", err)
	}
	playback, err := player.New(mpvSocketPath)
	if err != nil {
		return fmt.Errorf("connect to mpv: %w", err)
	}

	defer playback.Close()
	playbackOutput, playbackOutputWarning := startPlaybackOutput(playback)
	favorites, favoritesErr := radio.OpenUserFavorites()
	hidden, hiddenErr := radio.OpenUserHiddenStations()
	pinned, pinnedErr := radio.OpenUserPinnedIntents()
	sessionPath, savedSession, sessionErr := openProgrammedSession()
	homeLayout, homeLayoutErr := readHomeLayout()
	leveling, levelingErr := loadAudioLeveling()
	roots, rootsErr := configuredLocalLibraries()
	variety, varietyErr := loadStationVariety()
	djSetProgressPath, djSetProgress, djSetProgressErr := openDJSetProgress()
	queuePath, queue, queueErr := openQueueState()
	progressPath, positions, progressErr := openMediaProgress()
	podcastPath, podcasts, podcastErr := openPodcastSubscriptions()
	episodePath, episodeRecords, episodeErr := openEpisodeStatus()
	episodeCachePath, episodeCache, cacheErr := openEpisodeCache()
	speedPath, speed, speedErr := openSpokenSpeed()
	podcastRelay, closePodcast, podcastRelayErr := remote.OpenStreamRelay()
	if closePodcast != nil {
		defer closePodcast()
	}
	directRadio := os.Getenv("DJ_MORSECODE_DIRECT_RADIO_RELAY") == "1"
	var radioRelay *remote.StreamRelay
	var radioRelayErr error
	if directRadio {
		var closeRadio func()
		radioRelay, closeRadio, radioRelayErr = remote.OpenStreamRelay()
		if closeRadio != nil {
			defer closeRadio()
		}
	}
	jellyfinLibrary, closeJellyfin, jellyfinErr := jellyfin.Open(os.Getenv("DJ_MORSECODE_JELLYFIN_URL"), os.Getenv("DJ_MORSECODE_JELLYFIN_USERNAME"), providerCredential("jellyfin"))
	if closeJellyfin != nil {
		defer closeJellyfin()
	}
	remoteLibrary, closeRemote, remoteErr := navidrome.Open(os.Getenv("DJ_MORSECODE_NAVIDROME_URL"), providerCredential("navidrome"))
	if closeRemote != nil {
		defer closeRemote()
	}
	extraLibraries, closeExtra, extraErr := openExtraRemoteLibraries()
	defer closeExtra()
	appleCatalog, appleErr := applemusic.New(providerCredential("apple"), os.Getenv(applemusic.StorefrontEnv))
	streamPreference, streamPreferenceErr := radio.ParseStreamPreference(os.Getenv("DJ_RADIO_CODEC"), os.Getenv("DJ_RADIO_BITRATE"))
	for _, err := range []error{retentionErr, pinnedErr, homeLayoutErr, levelingErr, rootsErr, varietyErr, sessionErr, djSetProgressErr, queueErr, progressErr, podcastErr, episodeErr, cacheErr, speedErr, podcastRelayErr, radioRelayErr, remoteErr, jellyfinErr, extraErr, appleErr, streamPreferenceErr} {
		if err != nil {
			catalogStatus = appendPlaybackStatus(catalogStatus, err.Error())
		}
	}
	reduced, feedbackErr := radio.OpenUserReducedStations()
	if feedbackErr != nil {
		catalogStatus = appendPlaybackStatus(catalogStatus, feedbackErr.Error())
	}
	lyricTrace, traceErr := openRadioLyricTrace(os.Getenv("DJ_MORSECODE_LYRIC_TRACE"))
	if traceErr != nil {
		return fmt.Errorf("could not create lyric trace file: %w", traceErr)
	}
	defer lyricTrace.close()
	interlude, interludeErr := readRadioInterlude(queuePath)
	if interludeErr != nil {
		catalogStatus = appendPlaybackStatus(catalogStatus, "Could not recover saved radio return.")
	}
	if playbackOutputWarning != "" {
		catalogStatus = appendPlaybackStatus(catalogStatus, playbackOutputWarning)
	}
	p := tea.NewProgram(model{
		PlaybackOutput:         playbackOutput,
		RadioInterlude:         interlude.Interlude,
		RadioInterludeRevision: interlude.Revision,
		RadioLyricTrace:        lyricTrace,
		ArtistProfiles:         artistProfiles,
		ReducedStations:        reduced,
		MediaQueuePath:         queuePath,
		MediaProgressPath:      progressPath,
		PodcastPath:            podcastPath,
		PodcastRelay:           podcastRelay,
		RadioRelay:             radioRelay,
		DirectRadioRelay:       directRadio,
		EpisodeStatusPath:      episodePath,
		EpisodeCachePath:       episodeCachePath,
		EpisodeCache:           episodeCache,
		SpokenSpeedPath:        speedPath,
		SpokenSpeed:            speed,
		EpisodeRecords:         episodeRecords,
		PodcastSubscriptions:   podcasts,
		MediaPositions:         positions,
		Navidrome:              remoteLibrary,
		Jellyfin:               jellyfinLibrary,
		ExtraRemoteLibraries:   extraLibraries,
		AppleMusic:             appleCatalog,
		MediaQueue:             queue.Upcoming,
		QueueOwnerID:           observationSink.SessionID,
		SkippedMedia:           queue.Skipped,
		MusicRoots:             roots,
		StationVariety:         variety,
		MusicDirectory:         configuredMusicDirectory(),
		PinnedIntents:          pinned,
		StreamPreference:       streamPreference,
		ProviderConfigErrors:   map[string]bool{"Jellyfin": jellyfinErr != nil, "Navidrome": remoteErr != nil, "Apple Music": appleErr != nil, "Podcast RSS": podcastErr != nil},
		Discoverer:             discoverer,
		SessionPath:            sessionPath,
		HomeLayout:             homeLayout,
		AudioLeveling:          leveling,
		SavedSession:           savedSession,
		DJSetProgressPath:      djSetProgressPath,
		SavedDJSetProgress:     djSetProgress,
		Player:                 playback,
		EnrichmentService:      enrichmentService,
		ContextService:         contextService,
		ObservationService:     observationService,
		ObservationHistory:     observationSink,
		ListeningProjection:    &listeningProjection{},
		LyricsVisible:          false,
		Favorites:              favorites,
		FavoritesError:         favoritesErr,
		HiddenStations:         hidden,
		HiddenStationsError:    hiddenErr,
		PlaybackStatus:         catalogStatus,
		CustomShortcuts:        shortcuts,
	})

	final, err := p.Run()
	_ = observationSink.FlushListeningTime()
	_ = observationSink.Checkpoint()
	if state, ok := final.(model); ok {
		state.stopStationPreview()
		if state.ASCIIVisualizer != nil {
			state.ASCIIVisualizer.playlist.stop()
		}
		if saved := state.saveDJSetProgress(time.Now(), true); saved.PlaybackStatus != state.PlaybackStatus {
			fmt.Fprintln(os.Stderr, saved.PlaybackStatus)
		}
	}
	return err
}
