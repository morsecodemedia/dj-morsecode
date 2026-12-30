# DJ MorseCode Roadmap

DJ MorseCode is a terminal listening app built around discovering internet radio and carrying that discovery into music, podcasts, and audiobooks. This roadmap lists capabilities still to build, finish, or verify. The [user manual](docs/USER-MANUAL.md) covers available features and the [architecture guide](docs/ARCHITECTURE.md) describes the system.

Start with live-radio lyric verification and timing, then use the findings to guide work on station metadata. Within each section, earlier items are the suggested starting points. Unchecked items are open. Labels identify existing directions, proposed additions, work that needs external verification, and deferred work.

## Live-radio lyrics and recording identity

- [ ] **Previously identified · Verify more live stations.** Build a repeatable verification matrix for stations with and without publisher metadata. Record timing error, track-version agreement, plain-text fallback, and recovery after switching endpoints. Use synthetic streams in CI and an opt-in listening checklist for real stations. Keep captured traces free of audio, lyric text, titles, and stream addresses.
- [ ] **Proposed · Read and compare lyric traces.** Summarize title-to-anchor and anchor-to-cue delays from existing traces. Compare two traces by timing source, continuity events, and cue delay so a regression has a visible cause.
- [ ] **Proposed · Test more stream conditions.** Extend synthetic playback coverage to different ICY intervals, encodings and codecs, missing metadata, stalled streams, and delayed updates. Check that an old cue cannot leak into a new airing.
- [ ] **Proposed · Detect calibration drift.** Compare reviewed marks across multiple airings of an endpoint, show the spread and confidence, and suggest a correction only when the evidence is consistent. Keep application and undo explicit.
- [ ] **Previously identified · Expand publisher and lyric-source coverage.** Add timestamped publisher metadata for stations where it improves track identity or timing. Evaluate authorized sources for plain and synced lyrics wherever current coverage is weak. Require credible version evidence before displaying synced lines.
- [ ] **Proposed · Triage recurring lyric misses.** Group repeated failures by recording and reason, then offer a reviewed path to retry, select a verified alternate, or attach a local LRC.

## Radio discovery, catalog, and station reliability

- [ ] **Previously identified · Gather better classification evidence.** Add useful publisher descriptions and richer recording evidence beyond existing ICY samples. Carry the source, observation date, and reason for each proposed field through import and refresh.
- [ ] **Previously identified · Extend reviewable classification.** Let the optional classifier suggest additional catalog fields, such as language or region, when the source supports them. Validate accepted values against the catalog schema and preserve listener edits.
- [ ] **Proposed · Expand directory coverage selectively.** Add sources that fill language, region, or community-radio gaps. Measure overlap with the existing directory adapters and preserve attribution and existing station IDs.
- [ ] **Proposed · Review directory and publisher conflicts together.** Group competing names, classifications, and endpoints into one field-level decision. Explain why a conflict was surfaced and recheck the reviewed baseline before saving.
- [ ] **Proposed · Verify metadata on backup streams.** Check whether a backup actually carries the same program, title format, and timing as the primary. Retain dated evidence so a station-wide timing adapter can be enabled or suppressed per endpoint.
- [ ] **Proposed · Make station maintenance repeatable.** Add an opt-in scheduled, bounded endpoint audit and a digest of newly broken, recovered, and permanently redirected streams. Use backoff and keep catalog replacements subject to review.
- [ ] **Proposed · Follow up on station discovery.** Allow a listener to mark a trial station as tried, keep it, or dismiss it. Feed those outcomes into future digests and explain which preferences influenced the next selection.

## Schedules, DJ Sets, and session programming

- [ ] **Proposed · Add more publisher schedule adapters.** Prioritize stations with reliable first-party listings and unmet guide coverage. Record schedule freshness and test cancellations, time zone changes, and daylight-saving boundaries.
- [ ] **Proposed · Add show-level discovery.** Browse upcoming programs across stations by topic, presenter, language, or time. Indicate which matches come from incomplete or stale listings.
- [ ] **Proposed · Finish managing one-off schedule changes.** List and undo upcoming overrides, flag overlaps with other sets, and cover the cases where the terminal slept or playback was already active at the scheduled start.
- [ ] **Proposed · Restore suspended programming across restarts.** Offer an explicit return to the interrupted live station, followed show, or DJ Set after finishing a media interlude in a later session.
- [ ] **Proposed · Match actual set playback against its plan.** Compare a rehearsal with the resulting recap and explain deviations caused by endpoint failures, unavailable queues, schedule changes, or deliberate listener actions.

## Host and broadcast your own show

Build a separate broadcast workflow that reuses DJ Sets, queues, and scheduling for show production. Support unattended scheduled shows, live shows, and scheduled shows with live segments.

- [ ] **Proposed · Set up a broadcast destination.** Start with a local rehearsal output and a configurable Icecast-compatible server. Test the connection and audio format before going on air. Store credentials privately and require confirmation before sending a live feed to a new destination.
- [ ] **Proposed · Build a show rundown.** Arrange local media, prerecorded voice breaks, station IDs, and live segments with cue notes and estimated running times. Flag missing files, timing gaps, and items that overrun the slot. Support reusable show templates.
- [ ] **Proposed · Review broadcast sources.** Limit the rundown to media the host has cleared for their broadcast and audio they choose to contribute live. Exclude ordinary listening streams and subscription playback from the broadcast input list.
- [ ] **Proposed · Pre-schedule unattended broadcasts.** Assign a rundown to a one-off or recurring slot with an explicit time zone. Run scheduled shows without an open terminal, detect overlapping bookings and missed starts, and persist playback state so a restart cannot launch the same airing twice.
- [ ] **Proposed · Host a live show.** Choose a microphone and monitor output, cue the next item privately, and control mic mute, gain, fades, and music ducking. Display the current item, elapsed time, audio levels, and confirmed on-air status.
- [ ] **Proposed · Mix live and scheduled segments.** Anchor live breaks and prerecorded segments to a countdown or a fixed airtime. Let the host take over and return to automation at a previewed cue. Play a configured fallback if a live segment is missed or ends early.
- [ ] **Proposed · Rehearse before going on air.** Run the full rundown locally with countdowns, cues, handoffs, and backup audio. Report missing devices, silence, clipping, and timing errors before the host connects a public output.
- [ ] **Proposed · Recover an interrupted broadcast.** Detect output loss, missing inputs, and stalled playback. Use bounded reconnects and a configured fallback when possible. Give the host an emergency stop and make the resume policy explicit for each slot.
- [ ] **Proposed · Publish show and now-playing information.** Send verified on-air metadata to the broadcast server and generate optional show listings with listening links, upcoming times, and schedule changes. Keep producer notes and connection details private.
- [ ] **Proposed · Record and review an airing.** Offer an opt-in local recording of the program mix and an as-aired rundown with cue times, transitions, overruns, and disconnects. Let the host explicitly export approved segments for replay or podcast publication.

## Unified show calendar

Extend the existing followed-show calendar so listeners can see external programming and their own broadcast schedule in one place. Start with radio listings, saved YouTube Live links with user-entered times, and locally scheduled broadcasts.

- [ ] **Proposed · Browse all shows in a single calendar.** Offer a compact agenda and day, week, and month views. Show what is live now and what starts next. Filter by source, station, channel, followed show, or owned broadcast, with the source visible on every entry.
- [ ] **Proposed · Bring in radio station schedules.** Combine supported publisher listings, followed shows, and imported station calendars. Open the program details or tune the station directly. Show when listings were last refreshed and flag missing or stale schedule data.
- [ ] **Proposed · Save upcoming YouTube Live DJ sets.** Paste an event link, enter or confirm its start time and time zone, and attach optional host or series details. Open the video in the browser from the event and allow reviewed edits when the organizer changes plans.
- [ ] **Depends on approved metadata access · Refresh YouTube event times automatically.** Verify an official metadata route before adding channel subscriptions or automatic status updates. Track rescheduled, canceled, live, and ended events where the source provides that information. Keep manually entered events usable on their own.
- [ ] **Proposed · Manage your broadcast schedule from the calendar.** Create or move one-off and recurring shows, edit the linked rundown, and show draft, scheduled, on-air, and completed states. Open rehearsal or live controls from the entry and warn when two owned shows overlap.
- [ ] **Proposed · Handle schedule changes across sources.** Keep stable event identities across refreshes, account for time zones and daylight-saving changes, and surface moves and cancellations. Allow personal overrides without changing the original publisher listing.
- [ ] **Proposed · Set reminders and review conflicts.** Choose reminder lead times per series or event, respect quiet hours, and show conflicts between listening plans and hosting commitments. Notify the listener when a followed event they saved moves or is canceled.
- [ ] **Proposed · Play Schedule.** Start a day’s listening plan from the calendar with one action. Preview the lineup and choose which scheduled stations and sets to include, then automatically tune or start each supported item at its scheduled time. Offer an explicit browser handoff for YouTube Live events that require it. Provide pause, skip, and stop controls and keep listening automation separate from the controls that put an owned broadcast on air.
- [ ] **Proposed · Configure schedule playback transitions.** Set what happens when two items overlap, a source goes offline, a show moves, or the app restarts mid-event. Show the next switch and its reason, resume only when the listener has enabled it, and avoid replaying a slot that already ended.
- [ ] **Proposed · DJ MorseCode Blind Blocks.** Reserve one-off or recurring time blocks for automatic discovery where no show or set is scheduled. Configure eligible station collections, genres, moods, energy, music libraries, and the mix of stations and songs. Apply saved exclusions and repeat limits when drawing selections. When a scheduled event begins, end the Blind Block and hand off at the scheduled time.
- [ ] **Proposed · Export selected shows to other calendars.** Extend the current iCalendar export to selected sources, date ranges, and series. Retain stable event IDs across exports and include public listening links. Keep private rundown details and broadcast credentials out of the export.

## DJ Notes, credits, and music discovery

- [ ] **Previously identified · Grow the sourced DJ Notes catalog.** Use the candidate report to prioritize recurring recordings without coverage. Add short, distinct facts backed by attributable interviews, recording credits, liner notes, or label archives, and verify recording-specific claims before publishing.
- [ ] **Proposed · Check note citations and provenance.** Report unavailable sources and claims that need re-review. Preserve citations per fact through edition updates and avoid treating a moved URL as new evidence.
- [ ] **Proposed · Preview the popup sequence for an edition.** Rehearse the facts eligible to appear during a recording, including pacing, cross-play recency, and the existing per-playback limit. Flag repetitive or overly long notes before saving.
- [ ] **Proposed · Explore recording relationships.** Browse verified covers, samples, alternate versions, and shared collaborators. Explain the relationship and offer an available library copy or an explicit browser handoff.

## Music libraries, playback, and queues

- [ ] **Proposed · Add release and artist browsing across libraries.** Browse albums and artist credits across local, Navidrome, and Jellyfin sources. Preserve edition and disc order and show which copies are playable.
- [ ] **Proposed · Resume large remote-library scans safely.** Checkpoint provider pages and retry interrupted scans without advancing the comparison baseline until a complete scan succeeds. Measure behavior against libraries beyond the current comparison cap.
- [ ] **Proposed · Detect local library moves during normal indexing.** Report moved roots and files with evidence, consolidate related repairs for bookmarks and queues, and require review before changing references.
- [ ] **Proposed · Add named queue revision history.** Compare revisions and restore selected entries or groups with a baseline check. Include edits made in another terminal.
- [ ] **Proposed · Recover deliberately from finite-media failures.** Distinguish temporary network failures, missing media, and authorization issues. Expose a bounded retry policy and allow an approved alternate to inherit the checkpoint only when its recording and duration are compatible.
- [ ] **Proposed · Add explicit output-device selection.** List available mpv outputs, save a preference, and recover to a working default when the preferred device disappears.
- [ ] **Needs account verification · Validate remote-library integrations.** Exercise real Jellyfin and Navidrome accounts for setup, multiple libraries, search, playback and seek, credential changes, and recovery. Document differences seen on the server versions tested.

## Spotify and YouTube Music backlog

- [ ] **Proposed · Improve browser handoff workflows.** Detect duplicate saved links and review changed destinations. Add playlist-level organization and handoff previews using data the listener supplied or has authorized access to.
- [ ] **Needs platform approval · Determine the permitted Spotify integration.** Confirm what catalog and device controls can be offered alongside other sources. If approved, validate account eligibility and device controls before integrating them. [Spotify Developer Policy](https://developer.spotify.com/policy)
- [ ] **Needs product decision and platform validation · Assess a visible YouTube Music player.** Decide whether a visible player belongs in a terminal-first product and confirm the approved playback surface before building it. [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)
- [ ] **Previously identified · Evaluate YouTube discovery separately.** Determine whether official video or playlist search adds meaningful coverage for existing handoffs, then validate the allowed search surface and quota before integrating it. [YouTube Data API search](https://developers.google.com/youtube/v3/docs/search/list)

## Apple Music

- [ ] **Needs a MusicKit-enabled app and subscriber · Validate native playback.** Verify authorization, eligible and ineligible accounts, storefront catalog selection, playback controls, and recovery. Use the [MusicKit probe](docs/MUSICKIT-PROBE.md).
- [ ] **Depends on live validation · Integrate native playback on supported macOS setups.** Connect verified playback events to Now Playing and listening history. Preserve browser handoff for setups where native playback is unavailable.

## Podcasts, transcripts, and audiobooks

- [ ] **Previously identified · Expand transcript and publisher coverage.** Add formats and timing variants backed by real publisher examples. Preserve cue order, timing, and speaker information where present, with readable untimed fallback.
- [ ] **Proposed · Verify which audio edition a transcript describes.** Flag timing risks from dynamically inserted ads, replaced enclosures, and alternate editions. Offer separately saved alignment when the listener can verify the match.
- [ ] **Proposed · Search publisher transcripts before downloading audio.** Let listeners explicitly fetch and index selected show transcripts for text search. Show access and cache status and keep fetches bounded.
- [ ] **Proposed · Make offline download policies work across shows.** Add pack priorities, per-show storage limits, and plan previews that account for existing downloads, partials, protected episodes, and concurrent jobs.
- [ ] **Proposed · Recover interrupted offline transactions.** Identify interrupted installs and orphaned media, then offer a reviewable path to recover, relink, or remove affected files without losing protected downloads or moments.
- [ ] **Proposed · Expand audiobook library formats.** Recognize ordered multi-file books beyond M4B through explicit grouping or dependable tags. Preserve chapter and part mapping for progress and bookmarks.
- [ ] **Proposed · Add book-level navigation.** Seek by chapter or whole-book position across parts with known durations, and carry the chapter and book context into saved moments and resume.
- [ ] **Proposed · Support bookmarked ranges that span parts.** Play a reviewed passage across audiobook files and retain a valid checkpoint within the passage after restart.

## History, portability, and recovery

- [ ] **Proposed · Explore listening across stations and sources.** Add drilldowns from listening totals into the recordings, shows, and sessions behind them. Link qualified radio listens to playable copies when the match is verified.
- [ ] **Proposed · Add retention previews for linked local data.** Show the effect of retention changes on the journal and derived reports, with clear controls for separately managed bookmarks, diagnostics, and calibration.
- [ ] **Proposed · Add an end-to-end migration manifest.** Coordinate the existing state, catalog, calibration, edition, and subscription transfers in one reviewed plan. List included records, destination conflicts, unresolved references, and separately managed data.
- [ ] **Proposed · Support optional offline-file migration.** Preview free-space requirements, verify assets against the source manifest, and restore metadata and playable files together with an explicit conflict policy.
- [ ] **Proposed · Rehearse rollback alongside upgrades.** Test older readers against representative newer state in isolated directories and provide a documented recovery route for data that cannot be downgraded.

## Privacy, performance, diagnostics, and releases

- [ ] **Proposed · Audit private data across all report and export paths.** Use synthetic identifiers to check diagnostics, trace files, terminal output, and artifacts. Document which explicit exports contain private paths, history, or publisher content.
- [ ] **Proposed · Verify credential lifecycle behavior.** Test credential replacement and removal, permission denial, expired credentials, and repeated prompt suppression.
- [ ] **Needs interactive verification · Validate OS keyrings.** Exercise permission prompts, locked or missing stores, and recovery on macOS Keychain and Linux Secret Service.
- [ ] **Proposed · Harden external media and metadata inputs.** Cover redirect limits, content-size limits, cancellation, malformed playlists and feeds, and the distinction between public sources and explicitly configured private servers.
- [ ] **Proposed · Add latency and memory budgets for long sessions.** Measure playback updates, lyric lookup, cross-source search, journal reopening, and sustained cache growth on representative large datasets. Track regressions with repeatable fixtures.
- [ ] **Proposed · Correlate playback incidents with provider and queue activity.** Expose a bounded, redacted timeline from an explicit capture and identify transport, metadata, storage, or credential failures.
- [ ] **Needs a tagged release · Verify live provenance.** Confirm that the first eligible release publishes the expected archives, checksums, dependency inventory, and attestations. Verify the artifacts as a consumer.
- [ ] **Proposed · Extend packaged upgrade coverage.** Exercise upgrades on the remaining architecture targets and check whether representative upgrade paths preserve station catalogs, calibration, and offline metadata.

## Terminal experience

- [ ] **Deferred · Complete the Bubble Tea interface pass after feature work.** Bring CLI-only reviews and recovery workflows into the terminal UI where they are useful. Unify previews, confirmations, and undo controls and keep the application usable in a narrow tmux pane.
- [ ] **Deferred · Finish accessibility and keyboard coverage.** Validate low-color and color-independent status, clear focus, Unicode width, screen-reader-friendly output, and navigation across supported terminal sizes.
- [ ] **Deferred by request · Revisit Station Health on Home.** Decide whether to offer a configurable summary once the Home layout is revisited. Station Health remains available under Info.
