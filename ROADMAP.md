# DJ MorseCode Roadmap

DJ MorseCode is a terminal listening app built around discovering internet radio and carrying that discovery into music, podcasts, and audiobooks. This roadmap lists capabilities still to build, finish, or verify. The [user manual](docs/USER-MANUAL.md) covers available features and the [architecture guide](docs/ARCHITECTURE.md) describes the system.

Start with live-radio lyric verification and timing, then use the findings to guide work on station metadata. Within each section, earlier items are the suggested starting points. Unchecked items are open. Labels identify existing directions, proposed additions, work that needs external verification, and deferred work.

## Live-radio lyrics and recording identity

- [ ] **Previously identified · Verify more live stations.** Run the live listening checklist against additional stations and confirm actual cue timing and recording agreement. See the [verification matrix and checklist](docs/USER-MANUAL.md#verify-live-radio-lyrics).
- [ ] **Previously identified · Expand publisher and lyric-source coverage.** The 24seven.FM adapter adds timestamped now-playing evidence to five documented endpoints. Add further publishers where verification identifies a timing or identity gap. LyricFind is a candidate for licensed plain and synced text, subject to access terms, track-level matching, and a comparison against existing coverage. Require credible version evidence before displaying synced lines. [LyricFind radio integration](https://investor.xperi.com/news/news-details/2020/DTS-Connected-Radio-Adds-Song-Lyrics-from-LyricFind-to-its-Global-Hybrid-Radio-System/default.aspx)

## Radio discovery, catalog, and station reliability

- [ ] **Proposed · Extend locale evidence in station refreshes.** CLI assisted import can review validated language and country suggestions. Add independent language and region decisions to the station refresh workflow when its UI is revisited.

## Schedules, DJ Sets, and session programming

- [ ] **Proposed · Expand named schedule coverage where feeds support it.** WWOZ adds a dated current-week schedule. KEXP, KUTX, and WFMU now supply explicit presenter information where their feeds expose it. Look for publishers with verified cancellation signals, wider dated coverage, or structured topic and language fields.

## Host and broadcast your own show

Build a separate broadcast workflow that reuses DJ Sets, queues, and scheduling for show production. Support unattended scheduled shows, live shows, and scheduled shows with live segments.

- [ ] **Needs live verification · Verify broadcast source interoperability.** The encoder preflight, connection check, and optional credential store are available. Verify server acceptance and listener audio against a deployed Icecast mount.
- [ ] **Needs live verification · Verify live production controls.** Manual crossfades, rundown timing, and configurable ducking are available in local workflows. Verify private monitoring, microphone capture, and mix transitions on physical devices.
- [ ] **Proposed · Update Ogg Opus metadata during a show.** The public listing and an opt-in title at stream start are available. Evaluate in-stream metadata changes and listener compatibility on a deployed mount.

## Unified show calendar

Extend the existing followed-show calendar so listeners can see external programming and their own broadcast schedule in one place. Start with radio listings, saved YouTube Live links with user-entered times, and locally scheduled broadcasts.

- [ ] **Proposed · Browse all shows in a single calendar.** Extend the CLI day, week, and month agenda to the terminal UI. Show what is on air and what starts next, with station, host, followed-show, and source filters.
- [ ] **Proposed · Link station schedule details to playback.** The CLI can refresh selected publishers and show program details and followed status. Add a direct tune action in the calendar UI pass.
- [ ] **Depends on approved metadata access · Refresh YouTube event times automatically.** The official `videos.list` route supports public video IDs and returns scheduled and actual times through `liveStreamingDetails`. Validate access with an approved project before building automatic updates or channel subscriptions. Handle missing videos as unavailable unless the source confirms cancellation. Keep manually entered events usable on their own. [YouTube Data API](https://developers.google.com/youtube/data/reference/rest/v3/videos/list) · [Video metadata](https://developers.google.com/youtube/data/reference/rest/v3/videos#liveStreamingDetails)
- [ ] **Proposed · Manage your broadcast schedule from the calendar.** Add in-calendar editing for rundown drafts and armed broadcasts, and open rehearsal and live controls from the event.
- [ ] **Proposed · Bring the reviewed Play Schedule lineup into the unified agenda.** The CLI can show what is on now and offer an explicit browser handoff for a saved YouTube event. Add playback and lineup controls to the calendar UI pass.

## DJ Notes, credits, and music discovery

- [ ] **Previously identified · Grow the sourced DJ Notes catalog.** Use the candidate report to prioritize recurring recordings without coverage. Add short, distinct facts backed by attributable interviews, recording credits, liner notes, or label archives, and verify recording-specific claims before publishing.
- [ ] **Needs account verification · Validate remote recording matches.** The CLI can resolve exact recording IDs from configured Jellyfin and Navidrome libraries. Verify results against populated real accounts, including older Jellyfin servers and libraries without recording tags.

## Music libraries, playback, and queues

- [ ] **Proposed · Expand edition browsing across complete catalogs.** The CLI browses local and bounded default-server previews. Add named server selection, reliable edition IDs, and shared comparison across providers.
- [ ] **Proposed · Support checkpointed Jellyfin catalog scans.** Navidrome can resume when its completed scan revision matches. Jellyfin needs a trustworthy snapshot identity before pages can be retained safely.
- [ ] **Needs account verification · Validate remote-library integrations.** Exercise real Jellyfin and Navidrome accounts for setup, multiple libraries, search, playback and seek, credential changes, and recovery. Document differences seen on the server versions tested.

## Spotify and YouTube Music backlog

- [ ] **Needs platform approval · Determine the permitted Spotify integration.** Confirm what catalog and device controls can be offered alongside other sources. If approved, validate account eligibility and device controls before integrating them. [Spotify Developer Policy](https://developer.spotify.com/policy)
- [ ] **Needs platform validation · Play YouTube video as ASCII in the terminal.** Start with a pasted YouTube video link. The higher-detail renderer, optional color, and playback controls work with the built-in demo and local video files. A YouTube link can open in the browser. Connecting YouTube video to the renderer depends on an authorized frame-access path. [YouTube IFrame Player API](https://developers.google.com/youtube/iframe_api_reference) · [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)
- [ ] **Needs product decision and platform validation · Assess a visible YouTube Music player.** Decide whether a visible player belongs in a terminal-first product and confirm the approved playback surface before building it. [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)
- [ ] **Previously identified · Evaluate YouTube discovery separately.** Determine whether official video or playlist search adds meaningful coverage for existing handoffs, then validate the allowed search surface and quota before integrating it. [YouTube Data API search](https://developers.google.com/youtube/v3/docs/search/list)

## Apple Music

- [ ] **Needs a MusicKit-enabled app and subscriber · Validate native playback.** Verify authorization, eligible and ineligible accounts, storefront catalog selection, playback controls, and recovery. Use the [MusicKit probe](docs/MUSICKIT-PROBE.md).
- [ ] **Depends on live validation · Integrate native playback on supported macOS setups.** Connect verified playback events to Now Playing and listening history. Preserve browser handoff for setups where native playback is unavailable.

## Podcasts, transcripts, and audiobooks

- [ ] **Previously identified · Expand transcript and publisher coverage.** The Podlove HTML adapter supports visible timing and speaker names where supplied. Add further formats when real publisher examples show unmet coverage, keeping cue order and readable untimed fallback.
- [ ] **Proposed · Integrate book-level navigation with active playback.** The CLI can review a whole-book or sidecar chapter position and save the next resume point. Add live seek and book context in Saved Moments during the UI pass.

## History, portability, and recovery

- [ ] **Proposed · Retain more verified historical airings.** Listening drilldown uses unambiguous, post-airing publisher schedule snapshots. Add bounded retention for these snapshots when newer listings replace them.
- [ ] **Proposed · Roll back a multi-component migration.** The component transfers preserve their individual review and consistency checks. Add a reviewed rollback only when the destination still matches the migration's recorded writes.

## Privacy, performance, diagnostics, and releases

- [ ] **Proposed · Extend private-export regression coverage.** Expand synthetic identifier checks beyond shareable diagnostic, incident, and trace output to additional portability and publisher-content commands. Keep the user manual’s export inventory current.
- [ ] **Needs interactive verification · Verify credential permissions and expiration.** The CLI supports replacement, removal, and prompt suppression after failed lookups. Verify denied prompts, expired server credentials, and OS store recovery with real devices.
- [ ] **Needs interactive verification · Validate OS keyrings.** Exercise permission prompts, locked or missing stores, and recovery on macOS Keychain and Linux Secret Service.
- [ ] **Proposed · Harden external media and metadata inputs.** Cover redirect limits, content-size limits, cancellation, malformed playlists and feeds, and the distinction between public sources and explicitly configured private servers.
- [ ] **Proposed · Measure sustained cache memory and lyric lookup latency.** The CLI performance check covers playback snapshots, history projection and library search. Add long-session cache growth and enrichment budgets.
- [ ] **Needs a tagged release · Verify live provenance.** Confirm that the first eligible release publishes the expected archives, checksums, dependency inventory, and attestations. Verify the artifacts as a consumer.

## Terminal experience

- [ ] **Deferred · Complete the Bubble Tea interface pass after feature work.** Bring CLI-only reviews and recovery workflows into the terminal UI where they are useful. Unify previews, confirmations, and undo controls and keep the application usable in a narrow tmux pane.
- [ ] **Deferred · Finish accessibility and keyboard coverage.** Validate low-color and color-independent status, clear focus, Unicode width, screen-reader-friendly output, and navigation across supported terminal sizes.
- [ ] **Deferred by request · Revisit Station Health on Home.** Decide whether to offer a configurable summary once the Home layout is revisited. Station Health remains available under Info.
