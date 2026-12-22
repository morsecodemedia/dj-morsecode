# DJ MorseCode Architecture

> "Every UI element must be backed by real data."

DJ MorseCode is a terminal-first music companion built around continuous discovery.

The application translates listening intent and explicit media selections into playback, delegates media transport to mpv, enriches playback with metadata and lyrics when available, records runtime evidence, derives meaningful listening history, and presents the resulting session through a Bubble Tea terminal interface.

The architecture intentionally separates source identity, programming decisions, playback, observations, enrichment, history, domain data, and presentation so each subsystem has a clear responsibility.

This guide describes the current runtime, its storage boundaries, and the design principles behind them.

---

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

The `library.MediaCatalog` scans one configured folder recursively for supported audio files. A local item keeps its canonical catalog root and relative path as source identity. Playback revalidates that identity and the regular file under the configured root when opening, including when replaying an older history entry. Local playback uses embedded tags when available and the filename as a title fallback.

The application owns a persistent queue of upcoming local tracks, curated media, Navidrome tracks, and podcast episodes. mpv loads one requested item at a time. When mpv is idle, a matching EOF advances the queue, and an item that fails to start or ends in error moves to a durable retry list with a reason. Stop, station changes, and events for superseded entries leave upcoming items available for a later explicit start.

The podcast provider reads RSS audio enclosures and publisher transcript links. Episode identity is scoped to the feed URL and episode GUID. A playback position is saved against source identity after a matching mpv playback sample. A resume action loads the original source and seeks after confirmation. Podcast transcripts and publisher chapter JSON are fetched on demand. Timed transcript cues can be searched and used as seek targets. Local M4B audiobooks use mpv’s embedded chapter list. Podcasts and audiobooks share the saved playback speed and use normal speed for music and radio.

## Listening History

Listening history is derived rather than independently mutated.

```text
Station observations -----+
Media observations -------+--> history.Derive() --> []history.Entry --> UI
Qualified radio listens --+
```

Home previews up to three recent entries when space permits. The full history groups entries by local day and supports entry-type filters and text and date search. Per-launch summaries count station visits, qualified radio tracks, and finite-media plays. The separate 7- and 30-day trends use confirmed tunes for station counts and first visits, and qualified radio tracks for artist counts.

The current projection includes:

- confirmed station tunes
- valid source-media playback observations
- qualified radio track listens

It excludes:

- tune requests
- tune failures
- raw radio playback observations

Entries are sorted chronologically and revisits are preserved.

This keeps history deterministic and prevents navigation behavior from rewriting listening chronology.

## Lyrics and Enrichment

Track initialization uses provider-normalized radio metadata or finite-media identity and available mpv tags. It starts independent enrichment and lyric paths.

- **Identity and context.** MusicBrainz candidates are scored and matched to observed artist, title, and duration when available. An accepted recording ID can yield release metadata, recording relationships, and a curated story keyed to that ID. The lead credited artist ID supports a separate MusicBrainz artist lookup. With `LASTFM_API_KEY` set, Last.fm contributes track and artist tags and on-demand related-track discovery.
- **Lyrics.** User-managed LRC takes precedence over the local LRCLIB cache and a live LRCLIB lookup. Finite media waits for a useful duration before starting remote lyric matching. Parsed lyrics carry plain lines or synchronized cues. Track Context shows the source and format independently of whether lyrics are visible.
- **DJ Notes.** A station return can use prior confirmed tune history. Notes for accepted recordings use curated stories, MusicBrainz recording relationships, release context, or artist facts. The popup lasts eight seconds and shares a 30-minute cooldown. Sourced notes remain in Track Context for the current track after the popup expires.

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

The listening sink retains raw observations for the current launch in memory and stores the journal records listed under [Local storage](#local-storage). History projects saved evidence together with the current session. Each launch starts a fresh recorder and assigns a new session ID to its listening records.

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
- station proposals, catalog overrides, and reviewed M3U updates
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

Owns the local audio catalog, user-managed lyric lookup, and the persistent lyric cache. Catalog items use source identities, and the catalog validates local playback paths. LRCLIB results can be reused from the user cache. Local music and user lyric files live outside the repository.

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
- picker state
- active session coordination
- pending tune state
- station identity reconciliation
- station failure recovery
- automatic rotation timing
- source-media selection and the persistent media queue
- catalog import, refresh, audit, and repair workflows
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

Config files live under the operating system’s user config directory, in `dj-morsecode/`. mpv uses a separate temporary socket per launch.

| Location | Contents |
| --- | --- |
| `listening-history.jsonl` | Append-only journal for confirmed and failed station tunes, confirmed media plays, qualified radio tracks, saved-track changes, and explicit vibe or mood choices, and confirmed endpoint outcomes. Raw playback samples and request traces stay in memory. |
| `stations.json` | Additions and field overrides keyed by stable station ID, with source and classification evidence where available. |
| `favorites/`, `hidden-stations/`, `pinned-intents/` | Markers for manual favorites, exclusions, and pinned vibes or moods. |
| `media-queue.json` | Upcoming finite media in playback order and skipped items with their failure reasons. Loading the queue after restart leaves playback idle. |
| `media-progress.json` | Saved positions for longer finite media keyed by stable source identity. |
| `podcasts.json` | Followed RSS feed URLs and display names. |
| `episode-status.json` | Podcast episode status and last activity by stable source identity. |
| `spoken-speed.json` | Playback speed preset for podcasts and audiobooks. |
| OS user cache under `dj-morsecode/podcast-feeds.json` | Most recently fetched episode lists for New Episodes. |
| OS user cache under `dj-morsecode/local-index.json` | Local music tags keyed by path, file size, and modification time. |
| `last-session.json` | Last confirmed station that matched its programmed intent, with the intent and its current energy criteria. Resume is a Home action that revalidates the station against the current catalog. |
| `lyrics/` | User-managed LRC files. `DJ_MORSECODE_LRC_DIR` can point to a different directory. |
| OS user cache under `dj-morsecode/lyrics/` | Cached LRCLIB results. |

Station navigation, active and pending playback, station exclusions for the current session, and the current DJ Note cooldown are launch-local. Saved-track removals are appended as changes and applied when the journal is read again.

---

# Session Intent

Vibes, moods, and genres are different user interfaces to the same programming abstraction.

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

Current-station and explicit exclusions stay in force as the recent-history window relaxes. Normal programming uses a window of three recent visits. `ChooseWithRecency` also reports the window used.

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

HTTP probes and podcast requests share a bounded redirect policy. A user-entered origin can use private networking at its configured host and port. Public requests connect to a checked public address. Podcast enclosures use a scoped loopback relay that applies the same policy to publisher redirects and forwards byte ranges. Direct radio playback uses mpv’s transport and its unsafe playlist protections.

Listening views reuse a chronological history projection until new listening records arrive. Podcast refreshes reuse validators from the cached feed. Unified search reads the local catalog and history immediately, and additional sources return through independent commands.

Portable state uses a versioned JSON export with reviewed merge. Local media identifiers stay relative to the library. Provider configuration and credential-bearing URLs are excluded, and OPML handles podcast subscriptions.
