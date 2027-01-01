# DJ MorseCode Architecture

> "Every UI element must be backed by real data."

DJ MorseCode is a terminal-first music companion built around continuous discovery.

The application translates listening intent and explicit media selections into playback, delegates media transport to mpv, enriches playback with metadata and lyrics when available, records runtime evidence, derives meaningful listening history, and presents the resulting session through a Bubble Tea terminal interface.

The architecture intentionally separates source identity, programming decisions, playback, observations, enrichment, history, domain data, and presentation so each subsystem has a clear responsibility.

This guide describes the current runtime, its storage boundaries, and the design principles behind them.

---

For installation and controls, see the [user manual](USER-MANUAL.md). The [roadmap](../ROADMAP.md) tracks shipped features and open work.

# Architecture

```text
Bubble Tea keys, ticks, and asynchronous results
  |
cmd/dj
  +-- programming and catalogs: radio, source, m3u, youtube, library
  +-- playback and track identity: player/mpv, metadata
  +-- evidence and listening views: observation, history
  +-- provider context: enrichment, context, musicbrainz, lastfm
  +-- lyrics: library, lrclib, lyrics, music
  +-- terminal presentation and input: ui, controls, cmd/dj views
```

`cmd/dj` owns the Bubble Tea model and connects these packages. On each tick it samples mpv, reconciles requested and confirmed playback, updates radio listening evidence, and refreshes the state used by the terminal. Catalog scans and remote enrichment return messages through the same update loop. Rendering reads that state without querying mpv.

---

# Core Architectural Distinctions

Several concepts that may look similar in the UI intentionally remain separate.

## Source Identity Is Not Playback Transport

A media source describes what an item is and where it came from.

mpv describes how that item is played.

```text
Source Media
    |
    | identity / provenance
    v
source.MediaItem
    |
    v
Player.Load()
    |
    v
mpv
```

A local track, YouTube video, radio station, or Last.fm discovery result carries a provider-neutral identity. Only playable items reach the player. Last.fm recommendations expose provider links in the UI.

Network transport is not itself a media type.

In particular:

```text
network playback != radio
```

Local audio and finite network media share a completion and queue lifecycle. Live radio uses station rotation and stream recovery.

## Navigation History Is Not Listening History

`radio.History` is browser-style station navigation state.

It supports:

- current station awareness
- backward navigation
- forward navigation
- recent-station avoidance
- station-selection policy

It contains a cursor and may truncate forward navigation when a new station is selected after navigating backward.

Listening history is different.

`history` derives chronological listening events from runtime observations.

```text
radio.History
    |
    +--> previous / next station navigation

observation
    |
    +--> history.Derive()
             |
             v
       chronological listening history
```

Navigating backward or forward does not redefine what was actually listened to.

## Observations Are Evidence, Not Presentation

The observation layer records runtime facts.

Examples include:

- station tune requested
- station tune confirmed
- station tune failed
- normalized radio playback metadata
- source-media playback

Observation History exposes this evidence for diagnostics.

Listening History projects only the evidence that currently represents a meaningful listening event.

The current inputs are:

```text
StationTuneConfirmed
        |
        +--> listening-history station entry

MediaObservation
        |
        +--> listening-history media entry

RadioTrackListen
        |
        +--> listening-history track entry
```

A raw playback observation captures metadata. A qualified radio track listen also requires verified playback over time. Tune failures feed Station Health. Saved-track changes and explicit vibe or mood selections share the journal and feed their own views or suggestions.

---

# Primary Runtime Flows

## Radio Programming

DJ MorseCode programs radio from user intent.

```text
User Selection
      |
      v
    Intent
      |
      v
   Criteria
      |
      v
    Match
      |
      v
Eligible Stations
      |
      v
Hidden / Failed / Recent Filtering
      |
      v
Weighted Candidate Selection
      |
      v
   Station
      |
      v
Player.Load()
      |
      v
Pending Tune
      |
      v
     mpv
```

A user may establish intent through:

- a vibe
- a mood family
- a genre
- a station collection

Direct station selection bypasses programming intent and gives control back to the user.

An active programmed intent survives station changes.

Normal programmed picks, Keep Cookin’, and automatic rotation use the same criteria and weighting. The navigation cursor can take priority when the listener presses Next. See [Session Intent](#session-intent) and [Station Selection](#station-selection).

## Station Playback Reconciliation

`Player.Load` returns an mpv playlist entry ID. `cmd/dj` records that ID with the requested station. A valid, active snapshot with the expected root entry confirms the tune and advances station navigation. The IPC client attributes mpv playlist redirects to the original root even when the displayed stream path changes.

The IPC client reads command replies and events from one buffered connection. Request IDs associate replies with commands, and socket deadlines bound stalled requests. Each application launch creates a private temporary IPC socket and manages its own mpv process.

A tune keeps its ordered endpoints under one station ID. Startup timeout, confirmed-stream recovery, and session failover are described under [Stream Failure Recovery](#stream-failure-recovery). The Inspector shows the current playback sample and recent endpoint events. Station Health derives warnings from durable tune outcomes independently of the session’s failed-station exclusions. Normal programmed selection defers stations during the 30-minute period after a flagged failure and can fall back to them when no other station fits.

## Source-Media Playback

Finite source media follows a different lifecycle from radio.

```text
Catalog Selection
      |
      v
source.MediaItem
      |
      v
Player.Load()
      |
      v
     mpv
      |
      v
Playback Identity
      |
      +--> track initialization
      |
      +--> MediaObservation
      |
      +--> enrichment
      |
      +--> lyrics
```

A successful `Player.Load()` request does not itself create a media observation.

Source-media playback is recorded after an active snapshot confirms the expected root. A very short item can also be confirmed by a matching EOF event if mpv reported that playback had started between ticks. Each confirmed load resets media deduplication so a deliberate replay creates its own visit.

A genuine revisit remains a new event:

```text
Media A
   |
   v
Media B
   |
   v
Media A
```

and:

```text
Media A
   |
   v
Radio
   |
   v
Media A
```

both preserve the second visit to Media A.

### Local files and the media queue

The local library can index embedded tags with ffprobe in the background. A cache keyed by file path, size, and modification time exposes existing tag results while the scan runs. An explicit rescan refreshes all tags.

Jellyfin search returns account- and server-scoped music items. The adapter signs in with a configured user account and uses a loopback relay for original audio. The access token stays in memory and is attached only to same-origin requests.

Navidrome search returns server-scoped artist, album, and track IDs. Artist results open album lists. Album tracks can be queued in disc and track order. History, Saved Tracks, and the queue use that source identity for replay. A session-local loopback handler forwards mpv stream and range requests to the configured server with the API key, which stays out of the media references and playback URLs.

Each `library.MediaCatalog` scans one root recursively for supported audio files. DJ MorseCode combines roots from `DJ_MORSECODE_MUSIC_ROOTS` and the optional legacy `DJ_MORSECODE_MUSIC_DIR`. A named item uses its configured library ID and relative file path for resume identity. The legacy catalog uses its canonical root and relative path. Playback validates the chosen root and regular file again, including when replaying older history entries. Named roots can move while their IDs stay the same. Local playback uses embedded tags when available and the filename as a title fallback.

The application owns a persistent queue of upcoming local tracks and books, curated YouTube media, Navidrome and Jellyfin tracks, and podcast episodes. mpv loads one requested item at a time. When mpv is idle, a matching EOF advances the queue, and an item that fails to start or ends in error moves to a durable retry list with a reason. Stop, station changes, and events for superseded entries leave upcoming items available for a later explicit start.

Named queues save editable snapshots. Loading a reviewed snapshot can append or replace upcoming media. Smart queues save generation rules and preview their results before replacing the queue. Local M3U8 exchange validates each file against its configured music folder. Saved Tracks can retain multiple approved source items and offer alternates after the primary fails.

When a finite queue starts during radio, the model holds the station and intent for an explicit return after the queue is exhausted. An active DJ Set adds a stage and elapsed checkpoint, which freezes its clock during the interlude. Scheduled rotation waits for a verified track boundary or the bounded deadline. Manual tuning and endpoint recovery keep their immediate paths. Manual tuning, Stop, and a fired sleep timer clear that pending return. Audio leveling applies a labeled mpv filter according to the radio, spoken-word, or music profile.

### Podcasts and audiobooks

`internal/podcast` reads RSS audio enclosures, publisher chapter JSON, and transcript links. The inbox projects cached episode lists and persisted episode status. Per-subscription opt-in rules use the same budgeted downloads as manual requests. Publisher transcripts and chapters can be stored beside a download and read before trying the publisher. Conditional refreshes run with bounded concurrency. Episode identity is scoped to the feed URL and episode GUID or enclosure fallback.

A downloaded episode retains that identity. Downloads use a bounded HTTP transfer, a private temporary file, a disk budget check, and publication of a completed audio file. A download can substitute for the normal podcast stream when the app resolves the playback address. Clearing a download keeps its resume position, status, and Saved Moments.

The app stores resume positions after attributed playback samples and seeks after the requested item confirms. Continue Listening projects in-progress podcasts and audiobooks. Saved Moments have their own source item and timestamp. The sleep timer uses wall-clock deadlines or the playing root and chapter boundary. End-of-item timers stop before queue advancement.

Publisher transcripts are fetched on demand and parsed into shared cues. Timed cues can drive search, speaker filtering, seeking, and Saved Moments. Supported timed formats include WebVTT, SRT, Podcast Namespace JSON, HTML with cue timing, media-time TTML with parallel timing, and Podlove XML. Podlove shortcode HTML and Changelog-style Markdown retain speaker names and published timestamps. Markdown turns without timing stay readable in source order. Reviewed transcript offsets can change at cue boundaries and are tied to the exact enclosure and transcript. Local M4B audiobooks use the embedded chapter list from mpv. Podcasts and audiobooks share a saved playback speed, and music and radio use normal speed.

## Listening History

Listening history is derived rather than independently mutated.

```text
Station observations -----+
Media observations -------+--> history.Derive() --> []history.Entry --> UI
Qualified radio listens --+
```

Home previews up to three recent entries when space permits. The full history groups entries by local day and supports entry-type filters, text and date search, CSV or JSON export, and entry details. Per-launch summaries count station visits, qualified radio tracks, and finite-media plays. The separate 7- and 30-day trends use confirmed tunes for station counts and first visits, and qualified radio tracks for artist counts. A separate projection aggregates confirmed playback samples by station or media type, with distinct audible, paused, and buffering durations. The journal batches these durations by day and applies the same pause, deletion, and retention rules.

The current projection includes:

- confirmed station tunes
- valid source-media playback observations
- qualified radio track listens

It excludes:

- tune requests
- tune failures
- raw radio playback observations

Entries are sorted chronologically and revisits are preserved.

The projection keeps navigation independent from listening chronology. Session pause suppresses new listening entries until resumed or the app relaunches. Reviewed date-and-type deletion checks for intervening journal writes before replacing the file. Optional retention applies the selected windows at startup. Tune failures and explicit bookmarks survive these listening-history operations.

## CLI reviews, local transfers, and broadcasts

CLI schedule tools use the same cached publisher and imported calendar data as the followed-show calendar. Personal overrides are stored separately from those source listings. Imported audiobook part manifests classify and order sibling audio files at library scan time.

Remote catalog refreshes keep an in-progress checkpoint apart from the completed comparison baseline. A checkpoint is reusable only for the same provider scan revision and prior baseline. The migration manifest groups component-specific exports and reviews. A private destination receipt binds reviewed imports to the source bundle and records progress across component boundaries. Offline migration verifies audio before passing it to the normal download installer, which enforces the destination storage rules.

Reversible migration runs those reviews against a private temporary profile, then records exact destination file changes before installing them under an exclusive profile lock. A durable receipt survives an interrupted apply or rollback. Rollback checks the installed content and file identity before restoration. Saved-track imports carry an ID on their journal rows so undo can remove just those entries while preserving later observations and edits.

The broadcast preflight tests the encoder and can check the destination connection. Armed output uses approved local audio, and the public schedule listing includes only the reviewed public fields. Broadcast credentials can come from the same optional OS store as other provider credentials.

## Lyrics and Enrichment

Track initialization uses provider-normalized radio metadata or finite-media identity and available mpv tags. It starts independent enrichment and lyric paths.

- **Identity and context.** MusicBrainz candidates are scored and matched to observed artist, title, and duration when available. An accepted recording ID can yield release metadata, recording relationships, and a curated story keyed to that ID. The lead credited artist ID supports a separate MusicBrainz artist lookup. With `LASTFM_API_KEY` set, Last.fm contributes track and artist tags and on-demand related-track discovery.
- **Lyrics.** Imported LRC overrides prefer an accepted recording ID or fall back to album and duration, then legacy artist/title overrides and user-managed LRC. These sources take precedence over cached and remote LRCLIB results. A playing Jellyfin track can fall back to lyrics on the exact server item after LRCLIB returns no usable lyrics. Finite media waits for a useful duration before starting remote lyric matching. Parsed lyrics carry plain lines or synchronized cues. Track Context shows the source and format independently of whether lyrics are visible.
- **DJ Notes.** A station return can use prior confirmed tune history. Notes for accepted recordings use curated stories, MusicBrainz recording relationships, release context, or artist facts. The popup lasts eight seconds and shares a 30-minute cooldown. Sourced notes remain in Track Context for the current track after the popup expires. The DJ Notes library browses personal notes, stories from qualified listens, and themed editions. Personal notes use an accepted recording ID and a reviewed source URL.

Remote provider work runs asynchronously. The model checks the track identity on return, and lyric responses must also match the expected lookup duration. Missing or late results leave playback running.

---

# Package Responsibilities

## source

Owns provider-neutral media identity, provenance, and source capabilities.

Core concepts include:

- `Kind`
- `Source`
- `ItemRef`
- `MediaKind`
- `MediaItem`
- catalog providers
- discoverers
- typed discovery requests
- discovery relevance

The package answers:

> What kind of media is this?

> Where did it come from?

> What stable provider identity does it carry?

Source identity does not determine playback transport.

## m3u

Owns M3U playlist ingestion.

Responsibilities include:

- basic M3U parsing
- extended M3U parsing
- `EXTINF` metadata handling
- playlist entry identity
- station proposal creation
- source provenance
- exposing station media through source capabilities

M3U parsing does not directly mutate the built-in radio catalog.

Imported entries become proposals for review. `cmd/dj` handles adoption and refresh, and `radio.Catalog` saves approved changes. M3U refresh preserves the catalog ID where it can match the URL, a unique feed item ID, or a unique name within the feed. Assisted single-stream import stores per-value evidence for the saved fields.

## youtube

Owns YouTube media identity and the current curated YouTube catalog.

Responsibilities include:

- supported YouTube URL parsing
- video identity
- playlist identity
- canonical media references
- curated media labels
- curated artist/title identity

YouTube does not own playback.

The selected URL is handed to the player, and mpv/yt-dlp handle transport.

Current YouTube playback is audio-only.

## lastfm

Owns Last.fm integration.

Responsibilities include:

- track information
- track tags
- artist tags
- contextual tag evidence
- similar-track discovery
- discovery relevance
- provider media identity

Last.fm currently acts as an enrichment/context and discovery provider, not as the playback engine.

## musicbrainz

Owns MusicBrainz integration.

Responsibilities include:

- recording search
- recording lookup
- canonical recording candidates
- recording IDs, credited artist IDs, and ISRCs
- release evidence and recording relationships
- lead credited artist profiles
- enrichment candidates

MusicBrainz results are matched against observed playback identity before being accepted.

## enrichment

Coordinates canonical track enrichment.

Responsibilities include:

- provider enrichment requests
- accepted/ambiguous/no-match status
- enrichment caching
- associating enrichment with playback identity

Enrichment must not block playback.

## context

Coordinates track-context providers.

Context is separate from canonical identity.

A track may have a stable canonical identity while several providers contribute tags, release evidence, artist profiles, or sourced notes.

## observation

Owns runtime evidence.

Observation types include:

- station observations
- radio playback observations
- source-media observations
- qualified radio track listens

The recorder owns transition deduplication.

The service coordinates recorder and sink behavior.

The listening sink retains raw observations for the current launch in memory and normally appends the durable records listed under [Local storage](#local-storage). On large journals it can rebuild a checkpoint from those records. An exact match restores the checkpoint directly. When extra records are appended, startup verifies the saved prefix and replays the tail. Journal replacement invalidates the checkpoint, and deletion removes it before replacing the journal. History projects saved evidence together with the current session. Each launch starts a fresh recorder and assigns a new session ID to its listening records.

Observation semantics should describe what happened, not how a UI intends to display it.

## history

Owns meaningful listening chronology.

`history.Derive()` projects observation evidence into chronological entries.

Current entry kinds include:

- station
- media
- track

The package:

- includes confirmed station tunes
- includes valid source-media observations
- includes qualified radio track listens
- preserves revisits
- sorts entries chronologically
- calculates per-launch summaries and listening trends

The history package does not own station navigation.

## radio

Owns radio programming and station-domain behavior.

Responsibilities include:

- curated station catalog
- station lookup
- semantic station metadata
- genres
- tags
- moods
- contexts
- energy
- dynamic catalog facets
- vibe presets
- mood families
- listening criteria
- station matching
- session intent
- browser-style station navigation history
- recent-station avoidance
- explicit station exclusion
- candidate selection
- controlled variety
- selection relaxation
- station proposals, catalog overrides, and reviewed M3U and portable-catalog updates
- catalog change history, selective rollback, and stable aliases for reconciled stations
- favorite and hidden station markers and pinned intent markers
- station health projection and endpoint ordering

The package answers questions such as:

> Which stations satisfy this listening intent?

and:

> Given these eligible stations and this navigation history, which station should be selected next?

The package does not load media.

Selection returns a station; the application decides when to ask the player to load it.

## player

Provides the playback-facing abstraction used by the application.

Responsibilities include:

- load media
- expose current media metadata
- expose playback position and duration
- expose current media path
- expose playback idle state and end-file evidence
- distinguish playback state used by application reconciliation
- determine the active timeline cue
- format playback information

The application should not need to understand mpv IPC commands or property names.

## player/mpv

Owns the mpv integration.

Responsibilities include:

- mpv IPC communication
- property retrieval
- playlist entry IDs, redirect attribution, and playback-end events
- media loading
- managed mpv process startup
- audio-only playback policy
- IPC readiness
- managed process shutdown
- IPC socket cleanup

DJ MorseCode launches mpv idle and globally disables video for the current product experience.

```text
DJ MorseCode starts
      |
      v
Start mpv --no-video
      |
      v
Wait for IPC readiness
      |
      v
Connect Player
      |
      v
Bubble Tea starts
```

On normal application shutdown, DJ MorseCode terminates the mpv process it owns and removes the IPC socket.

mpv owns media transport and audio playback.

DJ MorseCode owns programming behavior and source semantics.

## metadata

Resolves playback metadata into track identity.

Radio streams frequently expose changing ICY/media-title data, while finite media may provide structured tags or curated source identity.

Metadata precedence depends on playback semantics.

Static stream metadata must not overwrite changing radio-track metadata.

Curated media can supply artist and title identity. Local files prefer embedded tags and use the filename as a title fallback. mpv supplies playback state and duration.

## music

The core parsed-music model.

Contains concepts such as:

- Song
- Cue
- CueType

`music` represents parsed musical information without knowing how that information was retrieved or displayed.

The package knows nothing about:

- mpv IPC
- radio selection
- source providers
- Bubble Tea
- terminal layout
- network retrieval

## lyrics

Parses lyric documents into domain objects.

Responsibilities include:

- parse metadata
- parse timestamps
- parse synchronized lyric cues
- construct lyric timelines

The parser does not perform network retrieval.

It parses documents.

## lrclib

Owns LRCLIB integration.

Responsibilities include:

- search remote lyric records
- identify an appropriate duration-aware result
- translate remote data into the music domain

LRCLIB is optional enrichment.

Failure to retrieve lyrics must never stop playback.

## library

Owns the local audio catalog, user-managed and imported lyric lookup, and the persistent lyric cache. Catalog items use source identities, and the catalog validates local playback paths. LRCLIB results can be reused from the user cache. Local music and user lyric files live outside the repository.

## Remote source adapters

`jellyfin` and `navidrome` expose account- or server-scoped media identity and relay authenticated playback. `jellyfin` can read lyrics associated with a playing server item. `applemusic` searches the configured storefront and returns browser destinations. Spotify and YouTube Music links also use browser handoff. The separate [MusicKit probe](MUSICKIT-PROBE.md) tracks live native playback validation.

`podcast` owns RSS, publisher chapters, transcript retrieval, and cue parsing. The app coordinates subscriptions, inbox filters, downloaded files, and playback. `remote` supplies shared URL validation, connection policies, bounded reads, and the podcast loopback stream relay.

## ui

Presentation only.

Responsibilities include:

- idle state
- current playback
- station information
- active session intent
- lyric state and synchronized timeline
- station picker
- source-media picker
- vibe picker
- mood picker
- genre picker
- chronological listening history
- raw observation history
- shared list rendering for application views
- controls and status

The UI never parses LRC syntax.

The UI never decides which station matches an intent.

The UI never decides which observations constitute listening history.

The UI renders application state and domain projections.

## controls

Owns semantic control resolution.

Keyboard input is translated into application actions based on the active control mode.

This keeps literal key bindings from becoming application-domain behavior.

## cmd/dj

The application orchestration layer.

Responsibilities include:

- Bubble Tea model and update loop
- keyboard interaction
- picker state, Home layout, palette, and contextual help
- active session coordination, custom set stages, checkpoints, and recaps
- pending tune state
- station identity reconciliation
- station failure recovery
- automatic rotation timing
- unified source search, local indexing, source-media selection, and persistent queue workflows
- podcast inbox, downloads, Saved Moments, and sleep timer
- catalog import, refresh, audit, repair, duplicate review, and publisher station schedules
- session resume, preference weighting, and time-of-day suggestions
- inspection, Track Context, follow mode, and DJ Note presentation
- mpv lifecycle coordination
- connecting domain decisions to playback
- connecting playback state to observations
- coordinating enrichment and lyrics
- connecting history projections to presentation

`cmd/dj` may coordinate packages, but domain rules should remain in the packages that own them.

For example:

```text
cmd/dj decides WHEN to choose another station.

radio decides WHICH stations are valid choices.

source describes WHAT media is and WHERE it came from.

player decides HOW to request playback.

mpv decides HOW media is transported and rendered as audio.

observation decides WHETHER a runtime fact is a new observation.

history decides WHICH observations represent listening chronology.

ui decides HOW application state is presented.
```

---

# State Ownership

Clear state ownership prevents UI observations from becoming accidental domain rules.

## mpv owns

- actual media playback
- playback position
- media duration
- current media path
- playback idle state
- raw stream/media metadata

## source owns

- media kinds
- source kinds
- source provenance
- provider item references
- provider-neutral media identity
- source capability contracts

## radio owns

- station definitions
- station semantics
- matching rules
- selection rules
- intent representation
- browser-style station navigation history

## observation owns

- runtime observation types
- transition deduplication
- session evidence storage and the durable listening journal
- radio-listen qualification, saved tracks, and explicit intent-choice records

## history owns

- listening-history entry semantics
- chronological projection, session summaries, and trends from observations

## enrichment/context owns

- canonical enrichment coordination
- contextual provider coordination

## cmd/dj owns

- current application session
- active intent
- pending station tune
- failed stations for the active session
- automatic rotation timing
- picker visibility and selection
- requested and confirmed source media
- upcoming finite-media queue and playback reconciliation
- orchestration between domains and player

## ui owns

- presentation
- layout
- terminal styles

## Local storage

Config and durable listening files live under the operating system’s user config directory, in `dj-morsecode/`. Rebuildable provider and library caches use the OS user cache unless listed below. mpv uses a separate temporary socket per launch.

| Location | Contents |
| --- | --- |
| `listening-history.jsonl` | Journal for tune outcomes, confirmed media plays, qualified radio tracks, saved-track changes, intent choices, and endpoint outcomes. New records append, and history deletion and retention rewrite the journal. |
| `listening-history.jsonl.checkpoint`, `history-retention.json` | Rebuildable history checkpoint and optional per-type retention settings. |
| `stations.json`, `stations.json.undo`, `stations.json.history` | Catalog overrides, latest undo snapshot, and recent changes for selective rollback. Catalog records can carry aliases, endpoint metadata, schedules, and reviewed evidence. |
| `station-collections/`, `external-catalogs.json` | Named subsets of station IDs and remembered portable catalog locations. |
| `favorites/`, `hidden-stations/`, `reduced-stations/`, `pinned-intents/` | Markers for favorites, exclusions, Less like this feedback, and pinned vibes or moods. |
| `home-layout.json`, `audio-leveling.json`, `station-variety.json` | Home actions, playback leveling profiles, and programmable recency and selection preferences. |
| `media-queue.json` | Upcoming finite media in playback order and skipped items with their failure reasons. Loading the queue after restart leaves playback idle. |
| `named-queues/`, `smart-queues.json` | Saved queue snapshots and queue generation rules. |
| `media-progress.json`, `media-bookmarks/` | Resume positions and named moments, keyed by source identity. |
| `music-links/` | Browser destinations and named link collections. |
| `podcasts.json` | Followed RSS feed URLs and display names. |
| `episode-status.json` | Podcast episode status and last activity by stable source identity. |
| `podcast-downloads/` | Offline episode audio, episode metadata, and keep markers. |
| `spoken-speed.json` | Playback speed preset for podcasts and audiobooks. |
| OS user cache under `dj-morsecode/podcast-feeds.json` | Most recently fetched episode lists for Podcast Inbox. |
| OS user cache under `dj-morsecode/local-index.json` | Local music tags keyed by path, file size, and modification time. |
| `last-session.json` | Last confirmed station that matched its programmed intent, with the intent and its current energy criteria. Resume is a Home action that revalidates the station against the current catalog. |
| `active-dj-set.json`, `saved-dj-sets/`, `dj-set-recaps.json` | Timed set checkpoint, saved programs, and station visits by stage. |
| `lyric-overrides/`, `personal-dj-notes/` | Reviewed lyric imports and recording-scoped personal notes. |
| `lyrics/` | User-managed LRC files. `DJ_MORSECODE_LRC_DIR` can point to a different directory. |
| OS user cache under `dj-morsecode/lyrics/` | Cached LRCLIB results. |

Station navigation, active and pending playback, the queue-to-radio return, sleep timers, temporary recording pause, station exclusions, and the current DJ Note cooldown are launch-local. Saved-track removals are appended as changes and applied when the journal is read again.

---

# Session Intent

Vibes, moods, genres, and station collections share the same programming abstraction. Collections add an allowed station-ID set. DJ Sets layer stage duration, energy, and optional collection constraints over the base vibe.

```text
Vibe -----+
          |
Mood -----+----> Intent ----> Criteria
          |
Genre ----+
```

Only one programmed intent is active at a time.

Selecting a new vibe, mood, or genre replaces the previous intent.

Selecting a station manually clears the active intent.

Selecting explicit source media also leaves radio programming intent.

This makes direct selection an explicit manual takeover.

Keep Cookin’ requests another matching station even when the navigation history has a forward entry. Surprise Me, Go Deeper, Encore, and Take Me Sideways select a station for a detour while retaining the programmed intent. Cool It Down and Go Harder change the exact energy constraint only after their requested station confirms.

Resume uses the saved intent and station when the station still matches and remains visible. The fallback is a normal programmed pick. Home can also suggest a vibe or mood from the last 90 days of explicit choices. The same six-hour local time block must contain choices on at least two dates. Resume and suggested starts require selection. Suggestions learn from explicit vibe and mood picker choices, including pinned presets.

---

# Station Selection

Station selection is intentionally separated into stages.

## Match

`Match()` determines eligibility from criteria.

Across dimensions, criteria are combined as AND conditions.

Within a dimension, values are alternatives.

Conceptually:

```text
(context = coding OR focus)
AND
(mood = calm OR dreamy)
AND
energy <= 2
```

## Navigation History

`radio.History` records station navigation state.

It supports:

- current station awareness
- backward navigation
- forward navigation
- recent-station avoidance
- station-selection policy

Consecutive additions of the same current station do not create duplicate navigation entries.

Navigating backward and forward moves a cursor rather than creating new tune events.

This structure is intentionally not the user-facing listening history.

## Select

Selection operates only on eligible candidates.

History filtering occurs before candidate choice.

The normal programmed chooser draws from the eligible pool with bounded weights. Favorites and qualified listens on the candidate can raise its weight. At least two qualified listens on other stations that share its genre or a tag can also add a small boost. The application stores the resulting criteria, recency decision, and applicable preference signals for Why This Station.

## Choose

`Choose()` combines matching and selection policy.

It:

1. matches criteria
2. applies explicit exclusions
3. excludes the current station when the caller requests it
4. avoids recent stations
5. progressively relaxes recent-history avoidance when necessary
6. chooses among the remaining valid candidates

Current-station and explicit exclusions stay in force as the recent-history window relaxes. Normal programming defaults to three recent visits. Discovery Variety can change that window and add preference weight for favorites or unfamiliar stations. `ChooseWithRecency` also reports the window used.

---

# Listening History

Listening history represents successful listening events rather than navigation state.

Current inputs are:

```text
StationTuneConfirmed
MediaObservation
RadioTrackListen
```

The projection is chronological and preserves revisits.

For example:

```text
23:27  Beastie Boys - Intergalactic
23:27  A Tribe Called Quest - Can I Kick It?
23:28  Hard Rock Radio FM
23:29  Beastie Boys - Intergalactic
```

The second Beastie Boys entry is intentional.

The listener left that media, listened to something else, and returned.

Radio history counts 30 seconds of audible playback for a recognized artist and title on a confirmed station. A qualified airing is written immediately and timestamped at the start of the first credited interval.

The observation tracker credits time between successive reliable, audible samples. It skips gaps longer than two seconds and intervals around pauses, muting, zero volume, buffering, or unavailable playback or metadata. A station change, retune, different track, or recognized ad, station ID, or program ends the airing. Case and quotation differences in the same artist and title keep the current airing. Each airing can produce one entry.

---

# Automatic Programming

A programmed station becomes eligible for rotation 30 minutes after confirmation. The tick skips rotation while playback is paused or idle. Automatic rotation, Keep Cookin’, and Next after the forward history is exhausted use the normal programmed chooser.

---

# Stream Failure Recovery

A station has a primary URL and optional ordered backups. When codec or bitrate preferences match the labels in `endpoint_metadata`, the selected endpoint moves to the front and the others keep their order.

An accepted tune has a 15-second grace period per pending endpoint. A paused tune’s grace period restarts on resume. If an endpoint fails to start, the next endpoint is attempted under the same station identity. A timed-out tune emits one failed tune outcome when its endpoints are exhausted. Programmed listening excludes that station for the session and attempts another eligible station.

After confirmation, four seconds of observed, unpaused idle playback can trigger recovery for the confirmed station. Recovery tries its remaining endpoints under the same station ID and preserves the original listening visit. If none work, a programmed session can try another eligible station. A manual tune stops after its own endpoints are exhausted. Stop or an accepted replacement load clears pending recovery.

Station Health warns after five consecutive failed tune outcomes for a station and clears the streak on a confirmed tune. The catalog audit checks HTTP reachability, redirect destinations, and shared URLs. Repair shows the replacement URL and the probe result before saving it to the original station ID. Probe results stay separate from playback outcomes. The endpoint health view reads persisted playback outcomes separately from station warning streaks. Backup promotion verifies audio and previews ordering before writing the existing station record.

---

# Guiding Principles

## Tell the Truth

Every UI element must be backed by real data.

No simulated transports.

No simulated playback.

No fake metadata.

Silence is represented as an intentional `STANDING BY` state rather than fake initial media.

## Playback Is Authoritative

Requesting playback is not the same as successfully playing media.

Application state should reconcile against actual player state before claiming that a station or source media played successfully.

Provider identity may describe what was requested.

mpv remains authoritative for whether playback actually happened.

## Identity Is Not Transport

Source identity and playback transport are separate concerns.

A provider may identify or discover media without becoming the playback engine.

Network transport must not be treated as synonymous with live radio.

## Evidence Before Intelligence

Observations record facts before higher-level features interpret them.

Listening history, station health, session intelligence, and personalization should derive from evidence rather than creating competing state models.

## Intent Over Tracks

DJ MorseCode is not primarily a playlist manager.

The central user concept remains listening intent:

> What should this session feel like?

Explicit source media may provide useful manual control without replacing discovery as the product's center of gravity.

## Parse Once

Documents are parsed into domain objects.

The UI never interprets LRC or playlist syntax.

## Enrichment Must Not Block Playback

Lyrics, metadata enrichment, contextual providers, and DJ Notes are optional.

Music should continue when enrichment is unavailable.

## Bubble Tea Is the Interaction Engine

Bubble Tea owns terminal interaction.

DJ MorseCode owns behavior.

The domain model should not depend on Bubble Tea.

## mpv Is the Playback Engine

DJ MorseCode should not reimplement a media player.

mpv owns playback.

DJ MorseCode owns programming, source semantics, session behavior, observations, and the listening experience.

## Iterate Before Abstracting

Abstractions are introduced after concrete behavior demonstrates the need for them.

Current abstractions such as source capabilities and observation/history separation were introduced after concrete integrations demonstrated the need.

Potential future abstractions include:

- additional playback adapters
- additional metadata providers
- additional lyric providers
- durable storage for additional observation kinds

Do not generalize a subsystem merely because it might someday have another implementation.

## Ambient Companion

DJ MorseCode should never demand attention.

The application should remain useful as another pane in tmux rather than becoming another application that requires constant management.

## Joy

Every feature should make someone smile.

## Remote input and portability

HTTP probes and podcast requests share a bounded redirect policy. A user-entered origin can use private networking at its configured host and port. Public requests connect to a checked public address. Podcast enclosures use a scoped loopback relay that applies the same policy to publisher redirects and forwards byte ranges. Direct radio playback normally uses mpv’s transport. The optional direct radio relay checks public destinations and redirects, accepts supported continuous audio types, and passes ICY metadata headers. Podcast enclosures and authenticated library relays reject playlist response types on their direct-media paths.

Listening views reuse a chronological history projection until new listening records arrive. Podcast refreshes reuse validators from the cached feed. Unified search reads the local catalog and history immediately, and additional sources return through independent commands.

Portable state uses a versioned JSON export with reviewed merge. Local media identifiers stay relative to the library and can carry a stable named-root ID. Import can translate these IDs, preview configuration and file resolution, and recheck it before applying changes. Queue edits and media-progress updates use advisory locks with a fresh on-disk read to preserve concurrent work. Settings editors reject stale writes under the same locking mechanism. Named queues, station collections, Music Links collections, personal DJ Notes, and DJ Set recaps are portable. Provider configuration and credential-bearing media references are excluded. OPML handles podcast subscriptions, and catalog transfer handles user stations and edited built-ins.


## Recovery, schedules, and provider boundaries

Recovery snapshots capture an allowlist of local JSON files, rotate on content changes, and use reviewed replacement. Terminals poll shared queue and progress files and validate reviewed edits under the state lock. The local media index polls on a separate interval and reuses metadata for unchanged paths. Root-scoped reindexing previews counts and checks the saved index before applying. Remote library refresh compares bounded batches of track metadata with a local digest baseline. Navidrome can reuse a baseline when an explicitly requested scan check finds the same completed scan. A partial or failed refresh preserves the prior baseline.

Publisher schedules enter through broadcaster adapters and a bounded local cache. Cached entries carry the last successful fetch time. Reminders require fresh data. The running app evaluates local DJ schedule rules and checkpoints mixed DJ Set stages, including their current item and remaining items. Dated schedule exceptions apply after loading publisher data, leaving the cache of broadcaster listings intact. DJ Sets can use followed broadcasts in any stage. Calendar export writes upcoming airings with stable event IDs. Normal queues have separate state.

Remote music source references identify the originating provider and library. The remote browser and discovery aggregate catalog results, then route album expansion, lyrics, and playback by the saved reference. Provider metadata clients share concurrency limits and publisher cooldowns. Stream transfers use their playback relay paths. Endpoint trend reports use the local observation journal. Opt-in recovery and rotation rules affect a session’s choices while preserving the station catalog. Playback incident exports contain bounded phase and timing data.

Edition browsing pages configured library catalogs under a track limit and shared deadline. It groups remote tracks by source-qualified album ID and local tracks by library and album folder. The playback enrichment store caps retained per-track results so memory for old metadata stays bounded in long sessions.

Release packaging generates a CycloneDX inventory from each compiled Go binary. CI verifies checksums and package smoke tests for each target. The tag workflow verifies the combined checksums, attests archives, inventories, and the checksum manifest, then verifies the signed bundle against each artifact, the release workflow identity, and the source tag before publishing. The archive smoke test compares the packaged inventory with the separately distributed copy.


## Live-radio lyric timing

The radio lyric clock tracks the active stream entry and track. Version selection uses broadcaster metadata, accepted enrichment, and LRCLIB candidates. Provisional plain text is kept in memory. Radio provider requests are canceled when the track changes, and request IDs prevent late responses from populating a later play of the same track.

A continuous playback transition can anchor the clock. Publisher timing can provide an alternate anchor after version checks and station or endpoint calibration. KEXP and The Current provide recent playlist airtime. The Current adapter reads serialized schedule and playlist data from its public page and scopes lyric timing to the station's direct endpoints. Radio Paradise can supply an estimate when trustworthy duration evidence is available. The clock advances with playback samples, preserves the last playing position across pauses and buffering, and drops its anchor on a discontinuity. A bounded retry can re-establish publisher timing for the same track. The lookup path records match provenance and caches confirmed misses briefly. User-supplied lyric folders and adjacent sidecars provide local inputs. Recording offsets change lyric cue selection while playback retains its normal position.


## Offline and automation workflows

Transcript export reads publisher metadata sidecars. A refresh replaces only transcript data after rechecking the existing sidecar and the download under the storage lock. Offline audit reports filesystem and manifest consistency from local files. Scheduled downloads persist due times and retry state in per-episode job files. A CLI runner claims due jobs under the same download lock used for manual work and verifies successful downloads against recorded size and checksums on demand. Reviewed podcast feed moves preserve episode identity when the publisher retains its GUIDs. Audiobook chapter sidecars provide a fallback for local files, and per-part completion timestamps are recorded alongside resumable checkpoints.

Portable restore can stop after dependency resolution and review. Queue group identifiers are scoped during export and regenerated during import. Scheduled playback claims its local minute under a per-configuration file lock before dispatching the set or profile, so concurrent terminals cannot start the same slot.

Queue handoff records a request under the playback lease. The active terminal stops its player and persists the final checkpoint before the receiving terminal resumes. Named queue edits preserve a snapshot for reviewed restore. A stale lease leaves its checkpoint available for recovery.

Filtered journal import previews selected event types and dates, deduplicates matching observations, and replaces the journal under its write lock. Listening time can carry cached program or active DJ Set context. The existing aggregate export remains available alongside the context export.
