# DJ MorseCode Roadmap

DJ MorseCode optimizes for discovery.

This roadmap records implemented features and the product directions still open. See the [user manual](docs/USER-MANUAL.md) for setup and controls, or the [architecture guide](docs/ARCHITECTURE.md) for runtime and storage details.

## Recent milestones

- [PR #34](https://github.com/morsecodemedia/dj-morsecode/pull/34) added portable collections, named queue management, reviewed catalog changes, personal DJ Notes, lyric imports, and history export.
- [PR #35](https://github.com/morsecodemedia/dj-morsecode/pull/35) added station and Music Links collections, queue editing, scoped lyrics, catalog rollback, podcast downloads, Continue Listening, sleep timers, DJ Set recaps, listening privacy, diagnostics, and history checkpoints.
- [PR #36](https://github.com/morsecodemedia/dj-morsecode/pull/36) added programmable stages, radio interludes, customizable Home, audio leveling, the show guide, catalog history, multiple local libraries, smart queues, the podcast inbox, expanded backup and retention, and incremental checkpoints.

### Release, radio programming, and reliability batch

| Area | Implemented |
| --- | --- |
| Release | Native macOS and Linux archives include the manual and checksums. The release workflow gates publishing on installation and real-mpv playback checks for amd64 and arm64 |
| Radio programming | Track-aware rotation with a two-minute ceiling, DJ Set interlude resume, and named listening profiles |
| Schedules | KEXP weekly listings in Pacific time and persistent followed shows with next airings and direct tune |
| Station maintenance | Endpoint reliability history, reviewable backup suggestions, and baseline-aware external catalog refresh |
| Library and queue | Grouped recording copies, reviewed local relinking, Play Next for tracks and albums, and queue preflight with approved replacements and Skipped |
| Podcasts and audiobooks | Offline publisher transcripts and chapters, per-show download rules, and ordered multipart M4B playback with shared resume and per-part moments |
| DJ Notes and history | Label archive stories keyed to MusicBrainz recordings and listening time by station and media type |
| Restore and diagnostics | Reviewed library mapping, stale-write protection for active queues, media progress and listening preferences, and a redacted playback incident timeline |

### Setup, programming, discovery, and maintenance batch

- Added guided setup, rotating recovery snapshots, actionable Doctor JSON, release rehearsal, undo for selected edits, cross-terminal state refresh, playback recovery, podcast resume, and shortcut remapping.
- Added followed-show calendars, KUTX schedules, reminders and quiet hours, scheduled and mixed-source sets, session programming rules, rotation preview, and recap comparisons.
- Expanded copy grouping, local indexing and relinks, smart queues, group edits, podcast cleanup, offline transcripts, audiobook progress, excerpts, and per-feed or per-book playback controls.
- Added DJ Note candidates, recording connections, listening reports, catalog evidence and coverage tools, portable station collections, an enrichment cache, provider budgets, media URL review, OS credential storage, and expanded portable preferences.
- Added release dependency inventories and provenance, performance budgets, multiple libraries per remote provider, and an explicit YouTube Music playlist browser handoff.

Manual and platform work remains open:

- **48. Apple Music native playback** needs a MusicKit-enabled app and a live subscriber account and storefront validation.
- **49. Spotify native integration** needs platform approval and a decision on the approved integration surface.
- **50. YouTube Music visible player** needs a product decision and platform validation. Playlist browser handoff is implemented.
- Release provenance will be verified on the first eligible tagged release. Live Keychain and Secret Service prompts and real Jellyfin and Navidrome accounts also need interactive validation.

### Listening workflows batch

- Added selective recovery and reference checks, recommendation explanations and rule editing, show-aware DJ Sets, and a tune-by-tune discovery trail.
- Added queue ownership and handoff, portable listening packs, dated station evidence, and timed pop-ups for reviewed DJ Notes.
- Added show and speaker filters with transcript moment and excerpt actions, and a narrow playback workspace with upcoming queue and schedule information.

### Live-radio lyrics and enrichment

- Added version-aware radio lyric lookup, plain text fallback for uncertain recording matches, and a playback-tracked sync clock with per-station calibration. KEXP playlist metadata can supply album evidence and an approximate airtime anchor when calibrated. [LRCLIB API](https://lrclib.net/docs.txt) · [KEXP playlist metadata](https://api.kexp.org/v2/plays/)
- Added published cue ranges for Podcast Namespace JSON and supported sequential media-time TTML transcripts. [Podcast Namespace formats](https://github.com/Podcastindex-org/podcast-namespace/blob/main/docs/examples/transcripts/transcripts.md) · [TTML timing](https://www.w3.org/TR/ttml2/#timing-attribute-vocabulary)
- Added a read-only station evidence report, reviewed genre and context updates, and six companion facts for confirmed recordings already in the DJ Notes catalog.

### Offline and automation workflows

- Added offline transcript listing, export to text, JSON, or WebVTT, and publisher transcript refresh that preserves downloaded audio and chapters. An offline audit reports missing manifests, damaged metadata, protection markers, and resumable partials.
- Added read-only recovery and portable-state previews, including DJ Set dependencies. Listening packs carry their opening followed show, and portable queues retain item groups with fresh group identifiers on import.
- Added schedule and listening-time CLI reports. Auto-start slots are shared across terminals to prevent duplicate scheduled playback.
- Radio lyric calibration reloads during playback. The clock can bridge a brief missed sample when the next player position is continuous.

### Radio evidence and offline operations

- Added deterministic radio lyric replay metrics, endpoint calibration comparison and reset, reviewed LRCLIB records, transient metadata rewind protection, opt-in AzuraCast publisher timing, and aggregate lyric coverage.
- Added baseline-checked catalog evidence plans, station endpoint risk and selection dry-run reports, WFMU schedules, and seven-day DJ Set rehearsal.
- Added a DJ Note research shortlist and the three-recording Inside the Arrangement edition.
- Added mixed HTML transcript timing, offline phrase and field search, transcript refresh and bookmark retime review, offline job preview and retry classification, queue snapshot differences, and isolated recovery rehearsal.

### Radio calibration and listening tools

- Added lyric timing explanations, multi-mark endpoint calibration, date-range coverage comparison, publisher recording-ID verification, and cue seeking for local lyric preview.
- Added local station calendar import, followed-show schedule changes, seeded DJ Set simulation, field-level catalog plan re-review, and endpoint maintenance ranking.
- Added the Instruments and Overdubs DJ Notes edition, durable transcript review plans, and transcript passage collections.
- Added offline pack planning, per-episode repair, reviewed audiobook part replacement, selective queue snapshot restoration, date-range listening recaps, history deletion impact previews, and reader validation during recovery rehearsal.

### Playback continuity and recovery

- Verified radio lyrics across mpv failover and added calibration history and undo, publisher adapter checks, timing anchor comparison, and local LRC audit.
- Added station reconciliation impact previews, paired DJ Set simulations, calendar replacement and retirement, station discovery digests, and reviewed DJ Note editions.
- Added local transcript editions, sequential passage playback, resumable offline packs, reviewed episode identities, audiobook migration rehearsal, and queue import preflight.
- Added lyric coverage retention and pruning, cross-feature state consistency checks, synthetic playback soak tests, and an isolated release upgrade rehearsal.

### Radio observability and listening portability

- Added an end-to-end ICY playback fixture, opt-in redacted lyric timing traces, publisher rejection reasons, reviewed LRC repairs, and endpoint calibration transfer.
- Added backup metadata checks, saved-station catalog comparisons, one-off set scheduling, discovery collections, and DJ Notes edition history.
- Added multi-edition transcript search and comparison, within-excerpt checkpoints, named offline packs, episode identity undo, and reviewed book-wide migrations.
- Added named queue repair, portable local editions, and CI checks for diagnostic redaction and archive upgrades.

## Current Foundation

DJ MorseCode currently provides:

- live internet-radio playback through mpv
- local and audio-only network-media playback with a finite-media queue
- direct station tuning
- mood, genre, and vibe-based station discovery
- browser-style station back/forward navigation
- cross-session listening history for confirmed station tunes, qualified radio tracks, and played media
- persistent station health warnings, recent outcomes, and retry in the Info menu
- persistent favorite stations and a recent listening preview on Home
- day-grouped listening history with entry-type filters
- a live playback and metadata inspector
- user-managed station configuration and reviewed local M3U imports
- Take Me Sideways detours, session intensity controls, and history-based station return notes
- provider-neutral source identity and provenance
- M3U playlist parsing and station proposals
- curated YouTube media playback
- Last.fm similar-track discovery
- playback controls for pause, mute, and volume
- tiered contextual keyboard controls
- normalized provider-specific stream metadata
- redirected-stream station reconciliation
- MusicBrainz identity and release enrichment
- Last.fm contextual tags
- station, playback, and source-media observations
- LRCLIB lyric discovery with local caching
- plain and synchronized lyric content

## Publisher and discovery follow-up

- Added calibrated SomaFM playlist timing for supported direct streams, plus replay fixtures that measure drift and reject ambiguous airing metadata.
- Ranked catalog evidence review by conflicts and age, added companion DJ Notes for three confirmed recordings, and expanded HTML transcript timing and speaker metadata support.

## Listening History

Listening history records confirmed station tunes and explicitly played source media across application sessions while preserving revisits chronologically. Radio tracks enter history after 30 seconds of verified audible playback in one airing.

History includes entry details, station retuning, local and curated media replay, per-launch session summaries, text and date search, and 7- and 30-day listening trends. Tracks can be saved from Now Playing or history and revisited in Saved Tracks, with replay and queue actions when the bookmark has a playable source. Saved Tracks can attach local, Navidrome, or Jellyfin copies to a bookmark, designate a primary, and offer approved alternates when that primary fails. Filtered history can be exported as CSV or JSON with display labels and timestamps. Press `p` in History to pause recording for the current launch or review a deletion by date range and entry type. Station failure diagnostics and explicit bookmarks are retained. Optional retention windows expire station tunes, radio tracks, and media entries independently at launch. Preview the initial deletion from History Privacy before enabling a window.

## Session Intelligence

### Keep Cookin'

Press `c`, then `k`, to pick another station matching the active vibe, mood, or genre at the current intensity. It returns to the programmed session after a detour even when Next would navigate forward through station history.

### Surprise Me

Favor less recently heard stations that fit the current programming criteria and energy for a one-station detour.

### Go Deeper

Favor less-heard stations in the same genre or connected by catalog tags.

### Take Me Sideways

Available during programmed listening. Take a one-station detour into another genre within one energy point and resume the original intent on the next selection.

### Cool It Down

Move to the nearest available lower energy level and use it for subsequent programmed selections. Other session criteria still apply.

### Go Harder

Move to the nearest available higher energy level and use it for subsequent programmed selections. The change takes effect when the new station starts.

### Encore

Choose a related station in the same genre at nearby energy, preferring shared tags and avoiding recent stations when possible.

### DJ Set

Start a timed set from Home with a preview of three energy stages. It follows the vibe’s range and inherits programmed station selection and recovery. Named sets retain the selected vibe, duration, and stage energies for later use. An interrupted set checkpoints its stage, elapsed time, and station. Home resumes it explicitly with the remaining time. Edit stage durations, energy ranges, and optional station collections from the DJ Set builder and preview matching stations for each stage. Press `r` in DJ Set for recent recaps with confirmed stations, stage energy, fallbacks, and direct retune.

## Personalization

Favorites and hidden stations persist across launches. Create or edit station collections from Home and start a session that only chooses from the collection. Hidden stations are excluded from automatic selection and can be restored from the hidden-stations picker.

Home can resume the last confirmed programmed session at its saved intensity. Favorite vibes and moods can be pinned from their pickers and launched from Home. Normal programmed selections give favorites and stations with qualified listens a modest preference among eligible candidates.

Qualified listens on other stations can boost stations with a shared genre or tag, including unheard stations. Why This Station shows the criteria, recency policy, and preference signals behind normal programmed choices. Home can suggest a vibe or mood based on repeated explicit choices in the same part of the day.

Discovery Variety configures the recent-station window and selection bias toward favorites, unfamiliar stations, or a balance. Why This Station describes the applied preference.

Listeners can give reversible Less like this feedback from the station picker or Why This Station. It reduces a station’s programmed selection weight.

## Station Health

Station Health persists confirmed and failed tunes across sessions. Open it from Info with `s` to see stations with five or more consecutive failed attempts. A successful tune clears the warning. For 30 minutes after a flagged station’s latest failure, programmed selection favors other eligible stations. Select a flagged station to inspect its latest outcomes and press Enter to retry. Station Health searches the full catalog by name, ID, genre, or tag, with Warnings, All, and Unobserved filters.

From Station Health, review durable endpoint outcomes, test a replacement primary URL, or verify and promote a configured backup under the same station ID. The endpoint comparison view previews each endpoint and shows its latest recorded outcome before reviewing a new order. Confirmed live streams attempt to recover through their remaining endpoints after a drop. Programmed sessions can then continue on another eligible station. Duplicate review shows stations with a shared configured URL or redirect destination, their endpoints, favorite status, and last confirmed listen. A reviewed hide retains the station identity and history. The Radio Show Guide displays current and upcoming programs from configured publisher schedules and can tune the selected station. Duplicate reconciliation can choose a primary station while retaining alternate stream endpoints and resolving earlier station IDs in favorites and history.

## DJ Notes

Inspired by VH1 Pop-Up Video.

Now Playing can briefly show station returns, release details, and notes about collaborators, recording locations, samples, and covers. Fifteen stories draw on firsthand interviews and recording research, each matched to a MusicBrainz recording. Open DJ Notes from Home and press Tab to cycle the editions. Recorded Together highlights how collaborators shaped three album tracks. From Demo to Record remains available. [The Shins](https://songexploder.net/the-shins), [Death Cab for Cutie](https://songexploder.net/death-cab-for-cutie), [The War on Drugs](https://songexploder.net/the-war-on-drugs). Track Context retains the recording notes and their sources. The local `dj-note-candidates` report ranks recurring qualified recordings for source research. Additional curated stories remain open as eligible recordings emerge. Track Context also supports reviewed personal notes with a source URL, stored locally against a confirmed recording. The Home library searches personal notes and sourced stories from qualified listening history, and supports editing and deleting personal notes.

### Examples:

> This guitar solo was recorded in one take.

> This band originally opened for Soundgarden.

> You haven't heard this station in eight months.

Notes should disappear automatically and never become walls of text.

## Playback Sources

Playback should not be permanently tied to one source.

The source layer now provides provider-neutral media identity, provenance, catalog capabilities, and discovery capabilities.

Current integrations include:

- built-in radio stations
- M3U station catalogs and proposals
- curated YouTube media and configured local music folders with stable library IDs, cached tag search and ordered album or folder queueing
- multiple Navidrome and Jellyfin libraries with music search, album queueing, and replay from history
- searchable and editable Spotify and YouTube Music links with reviewed bulk import, named collections, URL export, and reviewed browser searches from Music Links or the current track context
- Apple Music storefront catalog search with browser handoff
- a reorderable, persistent queue with a retry list, searchable named queue snapshots with reviewed additions, removals, and reordering, and seek and resume for finite media
- named queue exchange through reviewed local M3U8 imports and exports, plus saved rules for smart queues
- radio interludes that offer to return to the previous station or intent after a finite queue ends
- opt-in audio leveling with separate settings for radio, music, and spoken word
- followed podcast RSS feeds with episode playback and publisher transcripts
- Last.fm related tracks from Now Playing and track history

The [MusicKit playback probe](docs/MUSICKIT-PROBE.md) exercises macOS authorization, subscription eligibility, and player controls. Live validation with a MusicKit-enabled app and a subscriber account is pending before wiring playback into the terminal or listening history.

### Spotify and YouTube Music backlog

- **Spotify platform approval.** Ask Spotify which catalog metadata and Connect controls it permits for an app that also plays radio and other services. If approved, validate the access tier and device controls in a separate probe before proposing terminal playback controls. [Spotify Developer Policy](https://developer.spotify.com/policy)
- **YouTube Music discovery.** Consider additional playlist handoff and an official visible video player as separate future product decisions. The public search API returns videos, channels, and playlists. YouTube’s API policies restrict separating audio and playing from a background player. [YouTube Data API search](https://developers.google.com/youtube/v3/docs/search/list), [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)

Spotify and YouTube Music playback uses browser handoff today.

The terminal renderer should care about what is playing, not where it came from.

Source providers should describe media and discovery.

Playback adapters should describe how media is transported.

Those responsibilities should remain independent.

## Lyrics and Enrichment

Lyrics should remain provider-agnostic.

Reliable lyric acquisition and readable lyric content remain the priority.

Current enrichment includes:

- MusicBrainz recording identity
- MusicBrainz release information, lead artist profiles, and recording credits
- Last.fm contextual tags
- user-managed local LRC files, reviewed local imports with adjustable timing stored against the recording or the available album and duration, and LRCLIB plain and synchronized lyrics
- an on-demand view with recording confidence, source links, and plain or synchronized lyric provenance
- album- and duration-aware LRCLIB matching with alternate selection and reversible version-specific rejection
- a collaborator browser with recording roles, artist profiles, and MusicBrainz links
- Jellyfin library lyrics for the exact server item when LRCLIB has no match

Potential future enhancements include:

- additional publisher transcript formats
- additional artist facts and sources

Lyrics availability and lyrics visibility should remain separate concepts.

The lyrics panel should default to hidden while still exposing whether lyrics are available.

## Catalogs

New stations from local or remote M3U feeds can be selected and reviewed in Tune. Saved feeds can be refreshed with a reviewed diff from Tune or the CLI. Tune supports selecting changes individually and confirming missing-station removals. A separate reviewed catalog transfer preserves stable IDs, endpoints, tags, and provenance for custom stations and edited built-ins. Stations can use ordered backup endpoints within a single tune attempt. Run `dj catalog-undo` to preview and undo the latest catalog change. Run `dj catalog-history` to review recent changes and restore selected fields when the later value still matches.

The catalog audit can check configured endpoints for reachability, redirects, and failures. Stations with labeled endpoints can prefer a codec or bitrate before trying the other endpoints in catalog order. Selected stations can also be checked for audio playback with a bounded mpv probe. The audit flags stations that share a configured URL or redirect destination for review.

## Catalog Intelligence

DJ MorseCode should make adding and maintaining stations substantially easier than manually researching and classifying them.

### Assisted Station Import

The single-stream importer uses ICY metadata and optional homepage title, description, Open Graph description, and station JSON-LD to suggest catalog genres, tags, moods, and contexts. An optional bounded ICY sample collects distinct artist–title pairs and shows which observations support the suggestions. A further opt-in resolves sampled recordings with MusicBrainz and can use track-level Last.fm tag evidence when configured. Directory reviews can preview audio before saving. Review the evidence and edit individual fields before saving. The catalog retains the original stream URL and evidence for the saved values. The station editor can refresh that evidence and review classification updates under the existing ID.

Classification can use publisher schedule descriptions and recurring artists from opted-in track samples. Other evidence sources to explore include:

- stream metadata and ICY headers
- station name and description
- declared genres
- homepage content
- richer track metadata beyond the optional ICY title sample
- existing DJ MorseCode catalog taxonomy

An opt-in executable classifier can suggest a station name, genre, tags, moods, contexts, and energy using the evidence and existing taxonomy. Station names require explicit acceptance in the review. Future classifier work could propose other catalog metadata.

Generated classifications must conform to DJ MorseCode's existing taxonomy rather than inventing arbitrary categories.

Imports should be reviewable before becoming part of the active catalog.

Generated values should retain enough provenance to understand why they were selected.

Radio Browser, Icecast / Xiph, and OpenStations are searchable from the Tune menu and CLI. A homepage lookup finds audio and playlist links published in the page. The station editor reviews changes under the original station ID. Combined search groups duplicate stream URLs and displays every matching directory. Results go through Assisted Station Import before saving. External catalog browses a portable version 1 station catalog from a local file or public HTTP(S) URL. Set `DJ_MORSECODE_STATION_CATALOG` for name searches, or enter `LOCATION | WORDS` in the location field. Selecting a result opens the standard import review. The station feed review can also remember multiple external catalogs and review their additions, edits, and missing entries before applying a refresh.

## Observability and Diagnostics

Observation History provides raw runtime evidence, but debugging should not require exiting DJ MorseCode or adding temporary logging.

The live, read-only inspector is available under Info with `p`. It includes:

- current mpv path
- idle state
- playback position and duration
- raw mpv metadata
- normalized playback metadata
- source media identity and provenance
- requested and confirmed playback entries
- latest station tune outcome and recent endpoint events for startup and recovery
- track identity
- enrichment status and provider
- lyric state and lookup duration

The inspector uses the playback snapshot from the normal application tick. Press `i`, then `d`, for connection checks covering configuration, reachability, credentials, and catalog responses. The view reports fixed status messages without provider URLs or tokens.

## Release and reliability

The app has a dependency doctor, a workflow for macOS and Linux archives on version tags, a shareable redacted Inspector report, and CI for tests, vet, vulnerability scanning, and real-mpv playback. Playback sampling runs off the interface update loop. History projections are reused until new listening data arrives. Journals of at least 4 MiB can reopen from a rebuildable checkpoint. For an append, DJ MorseCode verifies the saved prefix and replays only the tail. A replaced journal or invalid checkpoint triggers full replay. Podcast Inbox uses conditional feed refreshes.

A reviewed portable state import can merge favorites, pinned intents, Saved Tracks, upcoming media, resume positions, named Music Links, named DJ Sets, hidden stations, Less like this feedback, named queues, Saved Moments, personal DJ Notes, station collections, Music Links collections, and DJ Set recaps. Podcast subscriptions can move via OPML.

## Interface

Home offers quick-start listening choices, favorite stations, and up to three recent listening entries. Customize Home with `H` to pin, reorder, or hide launch actions. Press `h` on Home to open the full history.

Station Health on Home is deferred. The Station Health view is available through Info with `i`, then `s`.

The station and Favorites pickers support search by name, genre, or tag. Follow Mode shows live station, track, and transport status in a compact terminal pane.

Search sources with `/`. The local index supplies cached matches while the folder and changed tags refresh in the background. Inspect per-source status and retry a failed source, and revisit recent discoveries through Home’s Discovery Recap. Use `Ctrl+K` to search commands or `?` for context-sensitive keyboard help. Home, scoped unified search, station import, media queue, listening history, Station Health, the transcript reader, Now Playing, Track Context, and station edit review adapt their controls for narrow panes. Additional interface work includes broader UI cleanup.

It should still feel like another pane in tmux rather than another application.

## Other Media

Followed RSS podcasts support episode status, a cached Podcast Inbox, a Continue Listening shelf shared with audiobooks, chapters, and searchable publisher transcripts. Local M4B audiobooks use embedded chapters. Both sources share speed and progress controls. The Live News & Talk picker opens spoken-word stations and can display program and presenter metadata. Publisher HTML, TTML, and Podlove XML transcripts support search and timed navigation when cue times are present. TTML supports media-time captions with parallel timing, sequential intervals with known preceding ends, and speaker metadata. [BBC News Labs TTML sample](https://github.com/bbc/subtitles-generator/blob/master/example-output/test-premiere.xml). The transcript reader falls back between published formats and lets listeners choose another available version and filter by publisher-provided speaker labels. Podcasts and audiobooks can save multiple named moments independently of resume progress. Timed transcript cues can create moments directly, and a searchable library on Home opens, renames, retimes, and deletes moments across episodes and books. The podcast inbox filters by show, status, and age and supports batch marking, queueing, and downloading. The offline manager shows progress and disk usage, enforces a storage budget, and previews cleanup while honoring protected episodes. Press `s` in an episode list to manage an individual download or `o` on Podcasts to open the offline manager. Open the sleep timer with `Ctrl+T` and choose a duration, the end of the episode or book, or the end of the current chapter when chapter timing is available.

Those modes should earn their way into the product rather than complicating the radio experience prematurely.

## Joy

Every feature should still make someone smile.

## Open work

| Direction | Status |
| --- | --- |
| Native Apple Music playback | Complete live authorization and playback verification with a MusicKit-enabled macOS app and subscriber account. See the [probe](docs/MUSICKIT-PROBE.md) |
| Spotify and YouTube Music | Browser handoff is available. Platform approval and the separate discovery and player directions remain in the [playback backlog](#spotify-and-youtube-music-backlog) |
| Catalog intelligence | Gather additional publisher and recording evidence and keep changes reviewable field by field |
| Enrichment and transcripts | Add sources or formats when they fill a gap in match quality, provenance, or publisher coverage |
| DJ Notes | Add sourced stories for confirmed recordings as candidates emerge |
| Interface | Continue improving compact layouts and contextual discoverability. Station Health on Home remains deferred |

## Radio, offline media, and reliability batch

This batch adds radio lyric calibration and retry behavior, reviewed publisher discovery, station recording and endpoint trends, opt-in station rotation and recovery, schedule exceptions and calendar export, follow-on show stages and DJ Set rehearsal, restartable offline download jobs and integrity checks, reviewed feed moves, episode speed and transcript cue reports, audiobook chapters and completion timestamps, saved moment collections, local reindexing and paged remote library change reports, named queue snapshots, acknowledged queue handoff, and listening-context exports and filtered journal import, copy review and preference, an opt-in direct radio relay, and local diagnostic commands. See the [user manual](docs/USER-MANUAL.md) for command and configuration details.

It also adds scheduled offline download jobs with persisted retry times, scan-aware Navidrome refresh, additional WebVTT and SRT publisher compatibility, direct-media response checks on existing relays and downloads, and release provenance checks before publishing. The first tagged release will exercise live attestation issuance and verification. That release and the platform-dependent playback work in the [playback backlog](#spotify-and-youtube-music-backlog) remain open.
