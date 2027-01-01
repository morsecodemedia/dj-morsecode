# DJ MorseCode Roadmap

DJ MorseCode is a terminal listening app built around discovering internet radio and carrying that discovery into music, podcasts, and audiobooks. This roadmap lists capabilities still to build, finish, or verify. The [user manual](docs/USER-MANUAL.md) covers available features and the [architecture guide](docs/ARCHITECTURE.md) describes the system.

Start with live-radio lyric verification and timing, then use the findings to guide work on station metadata. Within each section, earlier items are the suggested starting points. Unchecked items are open. Labels identify existing directions, proposed additions, work that needs external verification, and deferred work.

## Live-radio lyrics and recording identity

- [ ] **Previously identified · Verify more live stations.** Run the live listening checklist against additional stations and confirm actual cue timing and recording agreement. See the [verification matrix and checklist](docs/USER-MANUAL.md#verify-live-radio-lyrics).
- [ ] **Previously identified · Expand publisher and lyric-source coverage.** 24seven.FM and The Current provide timestamped publisher evidence for their supported direct endpoints. Add further publishers where live listening identifies a timing or identity gap. LyricFind is a candidate for licensed plain and synced text, subject to access terms, track-level matching, and a comparison against existing coverage. Require credible version evidence before displaying synced lines. [LyricFind radio integration](https://investor.xperi.com/news/news-details/2020/DTS-Connected-Radio-Adds-Song-Lyrics-from-LyricFind-to-its-Global-Hybrid-Radio-System/default.aspx)

## Radio discovery, catalog, and station reliability

Station refresh supports separate review of language and country when the publisher supplies evidence.

## Schedules, DJ Sets, and session programming

- [ ] **Proposed · Expand named schedule coverage where feeds support it.** WWOZ adds a dated current-week schedule. The Current supplies dated current and past airings with host information. KEXP, KUTX, and WFMU supply presenter information where the publisher exposes it. Look for publishers with verified cancellation signals, wider dated coverage, or structured topic and language fields.

## Host and broadcast your own show

Build a separate broadcast workflow that reuses DJ Sets, queues, and scheduling for show production. Support unattended scheduled shows, live shows, and scheduled shows with live segments.

- [ ] **Needs live verification · Verify broadcast source interoperability.** The encoder preflight, connection check, and optional credential store are available. Verify server acceptance and listener audio against a deployed Icecast mount.
- [ ] **Needs live verification · Verify live production controls.** Manual crossfades, rundown timing, and configurable ducking are available in local workflows. Verify private monitoring, microphone capture, and mix transitions on physical devices.
- [ ] **Needs deployment verification · Update Ogg Opus metadata during a show.** The public listing and an opt-in title at stream start are available. A local FFmpeg test decodes both synthetic segments of a chain with distinct title headers. Verify chained headers and mount metadata API behavior with deployed Icecast and representative listeners before enabling live title changes. [Ogg Opus specification](https://www.rfc-editor.org/rfc/rfc7845.html) · [Icecast admin interface](https://www.icecast.org/docs/icecast-trunk/admin_interface/)

## Unified show calendar

The terminal calendar now shows radio schedules, saved YouTube events, and owned broadcasts in day, week, and month views. It includes filters, station playback, reviewed Play Schedule controls, and broadcast draft, armed occurrence, rehearsal, and live actions.

- [ ] **Needs a YouTube Data API project · Verify public live metadata against real events.** Saved video IDs can refresh through `videos.list` with a configured API key. Fixtures cover rescheduled, live, ended, and unavailable responses, and manually saved times remain usable offline. Verify real upcoming, changing, and ended events from an enabled project. [YouTube Data API](https://developers.google.com/youtube/data/reference/rest/v3/videos/list) · [Video metadata](https://developers.google.com/youtube/data/reference/rest/v3/videos#liveStreamingDetails)

## DJ Notes, credits, and music discovery

- [ ] **Previously identified · Grow the sourced DJ Notes catalog.** Use the candidate report to prioritize recurring recordings without coverage. Add short, distinct facts backed by attributable interviews, recording credits, liner notes, or label archives, and verify recording-specific claims before publishing.
- [ ] **Needs account verification · Validate remote recording matches.** The CLI can resolve exact recording IDs from configured Jellyfin and Navidrome libraries. Verify results against populated real accounts, including older Jellyfin servers and libraries without recording tags.

## Music libraries, playback, and queues

Edition browsing supports paged catalogs, named servers and comparison across sources. It keeps provider album IDs separate.
- [ ] **Proposed · Support checkpointed Jellyfin catalog scans.** Navidrome can resume when its completed scan revision matches. Jellyfin item IDs and item-level ETags identify individual entries. Verify a catalog-wide revision that survives paging and changes for added, removed, and edited tracks before enabling checkpoint reuse. [Jellyfin item model](https://typescript-sdk.jellyfin.org/interfaces/generated-client.BaseItemDto.html)
- [ ] **Needs account verification · Validate remote-library integrations.** Exercise real Jellyfin and Navidrome accounts for setup, multiple libraries, search, playback and seek, credential changes, and recovery. Document differences seen on the server versions tested.

## Spotify and YouTube Music backlog

- [ ] **Needs platform approval · Determine the permitted Spotify integration.** Confirm what catalog and device controls can be offered alongside other sources. If approved, validate account eligibility and device controls before integrating them. [Spotify Developer Policy](https://developer.spotify.com/policy)
- [ ] **Needs platform validation · Play YouTube video as ASCII in the terminal.** Start with a pasted YouTube video link. The higher-detail renderer, optional color, and playback controls work with the built-in demo and local video files. A YouTube link can open in the browser. Connecting YouTube video to the renderer depends on an authorized frame-access path. [YouTube IFrame Player API](https://developers.google.com/youtube/iframe_api_reference) · [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)
- [ ] **Needs product decision and platform validation · Assess a visible YouTube Music player.** Decide whether a visible player belongs in a terminal-first product and confirm the approved playback surface before building it. [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)
- [ ] **Previously identified · Evaluate YouTube discovery separately.** Official search can find public videos or playlists by keyword for browser handoff. Google documents a separate default quota of 100 search calls per day. Validate the result quality and actual quota with an enabled project before adding discovery. [YouTube Data API search](https://developers.google.com/youtube/v3/docs/search/list)

## Apple Music

- [ ] **Needs a MusicKit-enabled app and subscriber · Validate native playback.** Verify authorization, eligible and ineligible accounts, storefront catalog selection, playback controls, and recovery. Use the [MusicKit probe](docs/MUSICKIT-PROBE.md).
- [ ] **Depends on live validation · Integrate native playback on supported macOS setups.** Connect verified playback events to Now Playing and listening history. Preserve browser handoff for setups where native playback is unavailable.

## Podcasts, transcripts, and audiobooks

- [ ] **Previously identified · Expand transcript and publisher coverage.** Podlove HTML and Changelog-style Markdown preserve speaker names and published timing where supplied. Add further formats when real publisher examples show unmet coverage, keeping cue order and readable untimed fallback.
- [ ] **Proposed · Integrate book-level navigation with active playback.** The CLI can review a whole-book or sidecar chapter position and save the next resume point. Add live seek and book context in Saved Moments during the UI pass.

## History, portability, and recovery

Listening drilldown retains dated publisher airing evidence for up to 90 days as schedule listings roll over.
Reversible migration stages catalog, calibration, listening editions, subscriptions, and portable state in a temporary profile. It tracks saved-track rows by import ID and restores only files written by the import. The profile lock prevents competing DJ sessions during apply and rollback, and a live queue lease prevents queue replacement.

Portable state imports label new saved-track rows with an import ID. Scoped undo removes those rows and preserves later saved-track edits and unrelated history.

## Privacy, performance, diagnostics, and releases

CI checks synthetic private identifiers in portable state, publisher calendars, broadcast listings, and diagnostic output.
- [ ] **Needs interactive verification · Verify credential permissions and expiration.** The CLI supports replacement, removal, and prompt suppression after failed lookups. Verify denied prompts, expired server credentials, and OS store recovery with real devices.
- [ ] **Needs interactive verification · Validate OS keyrings.** Exercise permission prompts, locked or missing stores, and recovery on macOS Keychain and Linux Secret Service.
External input checks cover redirect and response size limits, cancellation, malformed playlists and feeds, and separate rules for public destinations and configured private servers.
Performance checks cover playback snapshots, history projection, library search, long-session enrichment cache churn, and fixture-backed lyric lookup latency.
- [ ] **Needs a tagged release · Verify live provenance.** Confirm that the first eligible release publishes the expected archives, checksums, dependency inventory, and attestations. Verify the artifacts as a consumer.

## Terminal experience

- [ ] **Deferred · Complete the Bubble Tea interface pass after feature work.** Bring CLI-only reviews and recovery workflows into the terminal UI where they are useful. Unify previews, confirmations, and undo controls and keep the application usable in a narrow tmux pane.
- [ ] **Deferred · Finish accessibility and keyboard coverage.** Validate low-color and color-independent status, clear focus, Unicode width, screen-reader-friendly output, and navigation across supported terminal sizes.
- [ ] **Deferred by request · Revisit Station Health on Home.** Decide whether to offer a configurable summary once the Home layout is revisited. Station Health remains available under Info.
