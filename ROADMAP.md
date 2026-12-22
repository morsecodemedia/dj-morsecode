# DJ MorseCode Roadmap

DJ MorseCode optimizes for discovery.

The roadmap is organized around product directions rather than promised release numbers. Features move into a release when they make the listening experience better without making the DJ demand more attention.

## Current Foundation

DJ MorseCode currently provides:

- live internet-radio playback through mpv
- audio-only finite network-media playback
- direct station tuning
- mood, genre, and vibe-based station discovery
- browser-style station back/forward navigation
- cross-session listening history for confirmed station tunes, qualified radio tracks, and curated media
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

## Listening History

Listening history records confirmed station tunes and explicitly played source media across application sessions while preserving revisits chronologically. Radio tracks enter history after 30 seconds of verified audible playback in one airing.

Listening history is intentionally separate from browser-style station navigation and from raw observation history.

Future work includes:

- source and provenance display
- session summaries
- listening intelligence

## Session Intelligence

### Keep Cookin'

Continue the current vibe.

### Surprise Me

Take an unexpected turn without breaking the mood.

### Go Deeper

Move toward less obvious selections, deep cuts, and musical neighborhoods outside the usual path.

### Take Me Sideways

Available during programmed listening. Take a one-station detour into another genre within one energy point and resume the original intent on the next selection.

### Cool It Down

Move to the nearest available lower energy level and use it for subsequent programmed selections. Other session criteria still apply.

### Go Harder

Move to the nearest available higher energy level and use it for subsequent programmed selections. The change takes effect when the new station starts.

### Encore

Stay in the current musical neighborhood without simply replaying what just happened.

## Personalization

Favorite stations can be marked in the station picker and opened from Home. Favorites persist across launches.

Potential directions include:

- disliked stations
- personalization from qualified radio listens
- preference learning
- session memory
- time-of-day behavior
- frequently used vibes and moods

The DJ should learn without turning listening into configuration work.

## Station Health

Station Health persists confirmed and failed tunes across sessions. Open it from Info with `s` to see stations with five or more consecutive failed attempts. A successful tune clears the warning. Select a flagged station to inspect its latest outcomes and press Enter to retry.

Future work may include review and rehabilitation of persistently unreliable stations. Use the recorded tune outcomes to support those decisions.

## DJ Notes

Inspired by VH1 Pop-Up Video.

Now Playing can briefly show how long it has been since a station was last heard. Other short contextual notes are future work.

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
- curated YouTube media
- Last.fm track discovery

Possible future playback or catalog adapters include:

- local libraries
- Jellyfin
- Navidrome
- Spotify
- Apple Music
- YouTube Music
- additional radio catalogs

The terminal renderer should care about what is playing, not where it came from.

Source providers should describe media and discovery.

Playback adapters should describe how media is transported.

Those responsibilities should remain independent.

## Lyrics and Enrichment

Lyrics should remain provider-agnostic.

Reliable lyric acquisition and readable lyric content remain the priority.

Current enrichment includes:

- MusicBrainz recording identity
- MusicBrainz release information
- Last.fm contextual tags
- LRCLIB plain and synchronized lyrics

Potential future enhancements include:

- additional lyric providers
- user-managed local LRC discovery
- richer lyric provenance
- transcripts for non-music media
- richer track and artist context
- enrichment confidence and provenance in the UI

Lyrics availability and lyrics visibility should remain separate concepts.

The lyrics panel should default to hidden while still exposing whether lyrics are available.

## Catalogs

Potential station-catalog improvements include:

- refreshing configured M3U feeds
- multiple endpoints per station
- preferred codec/quality selection
- endpoint failover
- catalog health tooling

## Catalog Intelligence

DJ MorseCode should make adding and maintaining stations substantially easier than manually researching and classifying them.

### Assisted Station Import

The single-stream importer proposes a station name and catalog genre from advertised stream metadata. Review and edit the proposal before saving. The catalog retains the original stream URL as provenance.

Future classification can use additional evidence:

- stream metadata and ICY headers
- station name and description
- declared genres
- homepage content
- current or sample track metadata
- existing DJ MorseCode catalog taxonomy

An LLM-backed classifier may use this evidence to propose:

- station name
- genre
- tags
- moods
- contexts
- energy
- other catalog metadata

Generated classifications must conform to DJ MorseCode's existing taxonomy rather than inventing arbitrary categories.

Imports should be reviewable before becoming part of the active catalog.

Generated values should retain enough provenance to understand why they were selected.

Future ingestion sources may include:

- station homepages
- M3U playlists
- external radio catalogs
- user-maintained catalog files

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
- latest station tune outcome
- track identity
- enrichment status and provider
- lyric state and lookup duration

The inspector uses the playback snapshot from the normal application tick.

## Interface

Home offers quick-start listening choices, favorite stations, and up to three recent listening entries. Press `h` on Home to open the full history.

Station Health on Home is deferred. The Station Health view is available through Info with `i`, then `s`.

Additional interface work includes:

- additional DJ Notes
- optional Follow Mode
- broader UI cleanup

It should still feel like another pane in tmux rather than another application.

## Other Media

The architecture may eventually support listening contexts beyond live music radio:

- podcasts
- audiobooks
- spoken-word streams
- local media

Those modes should earn their way into the product rather than complicating the radio experience prematurely.

## Joy

Every feature should still make someone smile.

## MISC TODO

### TODO: Station Health
  → review and rehabilitation for persistently unreliable stations

### TODO: Catalog evolution
  → refreshed M3U feeds
  → homepage evidence for assisted station import
  → taxonomy-constrained LLM classification
  → review/provenance workflow

### TODO: Session Intelligence
  → Keep Cookin'
  → Surprise Me
  → Go Deeper
  → Encore

### TODO: Experience/UI
  → additional DJ Notes
  → optional Follow Mode
  → broader UI cleanup
