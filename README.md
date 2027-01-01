# DJ MorseCode

**A terminal DJ for continuous musical discovery.**

There was something magical about never knowing what came next.

Modern streaming services optimize for control.

DJ MorseCode optimizes for discovery.

It should feel like sitting beside a great late-night radio DJ that somehow always understands your mood.

[User manual](docs/USER-MANUAL.md) · [Roadmap](ROADMAP.md) · [Architecture](docs/ARCHITECTURE.md)

## Philosophy

The goal is not to play exactly the songs you ask for.

The goal is to keep you in the groove.

You shouldn't think about playlists.

You shouldn't think about albums.

You shouldn't even have to think about songs.

You think about a feeling.

DJ MorseCode handles the rest.

### Continuous Discovery

Every song should feel like it belongs.

Every song should also feel like a pleasant surprise.

### Infinite Radio

Music keeps moving without playlist management, queue management, or decision fatigue.

You get what you get.

If you're not feeling it, move on.

If it hits, enjoy the ride.

### Ambient Companion

DJ MorseCode should never demand attention.

It quietly enhances your workspace.

It should feel like another pane in tmux rather than another application.

### Joy

Every feature should make someone smile.

---

## What DJ MorseCode Does

DJ MorseCode is a terminal-based listening companion that turns intent into continuous music while keeping discovery at the center of the experience.

Internet radio remains the heart of the DJ, but playback is no longer architecturally tied to radio. DJ MorseCode can also play curated source media through the same playback, enrichment, lyric, observation, and history pipelines.

Instead of building playlists, choose how you want to listen:

- **Vibes** describe the session: Focus, Discovery, Energy, or Wind Down.
- **Moods** describe how the music should feel.
- **Genres** describe the musical neighborhood.
- **Stations** let you take direct control when you already know what you want.
- **Source media** provides explicitly curated on-demand listening when appropriate.

DJ MorseCode selects appropriate internet radio stations, remembers where it has been, introduces variety, rotates stations during programmed sessions, and recovers from failed streams without abandoning the listening intent.

mpv handles audio playback while DJ MorseCode handles programming, source identity, enrichment, observations, and listening history.

- Calibrate live radio lyrics for individual stream endpoints and adjust lyrics for confirmed recordings. Browse sourced DJ Notes and tune with endpoint reliability history.
- Follow broadcaster shows, export their airings to a calendar, and rehearse a DJ Set before playback.
- Schedule and verify podcast downloads, read publisher transcripts offline, and use local audiobook chapter sidecars.
- Refresh configured music libraries, restore named queue snapshots, and hand off playback between terminals with a saved checkpoint.

The [user manual](docs/USER-MANUAL.md) covers setup, CLI commands, playback controls, and data management.

## Quick Start

### Requirements

Use macOS or Linux, a terminal with Unicode support, and mpv. Install yt-dlp for curated YouTube audio and FFmpeg for local tag indexing with ffprobe. Building from source uses the Go version in [go.mod](go.mod), currently Go 1.26.12.

On macOS with Homebrew:

```bash
brew install mpv yt-dlp ffmpeg
```

### Build and run

```bash
git clone https://github.com/morsecodemedia/dj-morsecode.git
cd dj-morsecode
go build -o dj ./cmd/dj
./dj doctor
./dj
```

Choose **Tune a station**, **Pick a vibe**, **Set a mood**, or **Choose a genre** on Home. DJ MorseCode starts and shuts down its own mpv process.

The release workflow packages macOS and Linux binaries for arm64 and amd64. Use the source build if the [GitHub Releases page](https://github.com/morsecodemedia/dj-morsecode/releases) has no matching archive. The [user manual](docs/USER-MANUAL.md#build-and-install) covers user-local installation, release checksums, and startup diagnostics.

## Controls

DJ MorseCode uses contextual controls. Available commands depend on the current control mode.

Core interactions include:

- choosing a station
- choosing a vibe
- choosing a mood
- choosing a genre
- choosing curated source media
- moving backward and forward through station navigation history
- viewing chronological listening history
- viewing raw observation history
- pausing and resuming playback
- muting and unmuting
- changing volume
- showing or hiding lyrics
- stopping playback and returning to Home
- signing off

Pickers support arrow keys and `j` / `k` navigation, `Enter` to select, and `Esc` to return.

The terminal footer displays controls for the current context. Press `?` for keyboard help, including in narrow panes where the footer is truncated. Press `c`, then `s`, to stop playback and return Home. Finite media returns Home when the current item and its queue finish.

During a programmed radio session, press `c`, then `x`, for **Take Me Sideways**. The DJ chooses an available station in another genre within one energy point of the current station and keeps the original session intent for the next selection.

Press `c`, then `[`, for **Cool It Down**, or `c`, then `]`, for **Go Harder**. The DJ picks the nearest available lower or higher energy level while keeping the other session criteria. Subsequent programmed selections use the new level once the station starts. If no station fits, playback continues at the current level.

During a programmed session, press `c`, then `e`, for **Encore** to find a similar station in the same genre. Press `c`, then `r`, for **Surprise Me** to favor less recently heard stations that fit the session. Press `c`, then `g`, for **Go Deeper** to favor less-heard stations in the same genre or with overlapping tags. The next programmed choice returns to the original intent.

Press `c`, then `k`, for **Keep Cookin’**. It picks a station within the active intent and intensity even if Next would move forward through station history.

**Resume Last Session** appears on Home after a programmed station has played. It restores the last confirmed vibe, mood, or genre and intensity. The DJ tries the saved station first if it still fits and is visible, then picks another eligible station if needed. Playback starts when you select Resume.

Press `f` on a highlighted vibe or mood to pin or unpin it. **Favorite vibes and moods** on Home opens your saved presets. Favorites and stations with qualified radio listens are slightly more likely to be picked during programmed listening.

Press `i`, then `f`, to enter **Follow Mode**. The compact pane shows playback state, volume, station, and track as space allows. Press `Esc` to return to the full view.

## Listening Modes

### Vibes

Vibes describe what you're doing rather than prescribing a genre.

Current presets include:

- Focus
- Discovery
- Energy
- Wind Down

A vibe becomes the active session intent. DJ MorseCode continues programming within that intent until you select something else or manually take control.

### Moods

Moods describe how the session should feel.

DJ MorseCode groups its richer station metadata into human-friendly mood families such as:

- Calm
- Dreamy
- Energetic
- Uplifting
- Adventurous
- Edgy
- Nostalgic
- Playful
- Thoughtful

### Genres

Genres are derived dynamically from the curated station catalog.

Adding a station with a new genre automatically makes that genre available to the genre picker.

### Stations

The station picker provides direct access to the curated radio catalog.

Press `/` in the station or Favorites picker to filter by station name, genre, or tag. Press Enter to finish typing, then select a result. Press Esc to clear an active filter.

Manual station selection clears any active vibe, mood, or genre intent. From that point DJ MorseCode stays on the station you chose until you make another selection.

### User Station Catalog

Add a `stations.json` file inside the local `dj-morsecode` user config directory. It contains a JSON array of station records. An existing station ID overrides only the fields you supply. Keep that ID when you change its name or URL so existing history, favorites, and health data still refer to it. To edit a station in the app, highlight it in the station picker and press `e`. Edit the name, homepage, tags, primary URL, or ordered backups, then press Enter to review changes and `s` to save.

```json
[
  {
    "id": "my-jazz-station",
    "name": "My Jazz Station",
    "stream_url": "https://example.com/radio",
    "backup_urls": ["https://example.com/radio-aac"],
    "endpoint_metadata": {
      "https://example.com/radio": {"codec": "mp3", "bitrate_kbps": 128},
      "https://example.com/radio-aac": {"codec": "aac", "bitrate_kbps": 96}
    },
    "genre": "Jazz",
    "energy": 2
  }
]
```

New stations need an ID, a name, and an HTTP(S) stream URL. Optional fields include `homepage`, `genre`, `tags`, `moods`, `contexts`, and `energy`. Use lower-case IDs with letters, digits, hyphens, or underscores. Energy runs from 1 to 5, with 0 meaning unspecified. Reload the app to apply file edits.

Review a local radio playlist with:

```bash
go run ./cmd/dj import-m3u ./stations.m3u
```

In Tune, press `i` after `t` to review an M3U file or URL in the app. Press Space to select individual stations or `a` to select all. Press Enter to review the batch, then `s` to save and make the stations available immediately.

The CLI importer skips invalid and duplicate streams, shows proposed stations, and saves only the numbers you approve. Enter `all` to approve the whole list or press Enter to cancel. An HLS manifest belongs in the catalog as a single stream URL.

In Tune → Import M3U, press Tab to switch to refresh, or press Ctrl+R to cycle through recognized saved feed origins. Review the new entries, URL changes, and missing stations. Press Space to toggle each change. Missing stations are kept unless selected for removal. Press `s` to save, then `y` if any removals need confirmation.

Run `go run ./cmd/dj refresh-m3u FILE_OR_URL` to compare a local or remote feed with the stations previously imported from that location. The preview reports additions, changes, and missing entries. Matching uses the stream URL, a unique feed ID, or a unique station name to preserve catalog IDs. Save with `s` to keep missing stations or `p` to remove them as part of the refresh.

Stations can list ordered HTTP(S) alternatives in `backup_urls`. DJ MorseCode tries them when an endpoint fails to start. Station Health counts one failed tune if the attempt exhausts the endpoints.

Set `DJ_RADIO_CODEC` and/or `DJ_RADIO_BITRATE` (in kbps) at launch to prefer a labeled endpoint. The DJ picks a matching codec and the closest labeled bitrate when configured. Ties use catalog order. After that endpoint, fallback continues in the original order.

Run `go run ./cmd/dj audit-stations [STATION_ID]` to check HTTP reachability for configured primary and backup URLs. It reports redirect destinations, HTTP statuses, and failures. The audit checks response headers and flags station IDs that share a configured URL or a reachable redirect destination. Review these matches before editing the catalog. Add `--audio` before a station ID to also check each of that station’s endpoints with a time-limited, silent mpv probe. The report lists HTTP reachability and audio verification separately.

In the terminal app, press `t`, then `b` to search radio directories. Press Ctrl+P to cycle through Radio Browser, Icecast / Xiph, OpenStations, and **All radio directories**. Press Tab to change the search field. Enter runs the search or opens the highlighted result for review. Press `s` in Assisted Station Import to save the reviewed station while playback continues. In the review, press `p` to hear up to 15 seconds of the stream and see available track metadata. Press `p` again or leave the review to stop the preview.

From the CLI, run `go run ./cmd/dj find-station name "KEXP"` for Radio Browser, or add `--directory xiph`, `--directory openstations`, or `--directory all` before the field. Name and genre work across all three. Use a two-letter country code such as `US` to search Radio Browser and OpenStations by country. Combined search groups matching stream URLs and lists their directories. A directory outage leaves results from the other directories available. The Xiph index refreshes on demand after an hour and retains its last usable cache.

Use `dj find-station --directory iprd language spanish` to search the International Public Radio Directory by language, or use `name`, `genre`, or `country`. IPRD searches use a separately cached directory and the same reviewed import workflow. [International Public Radio Directory](https://iprd-org.github.io/iprd/api/)

DJ MorseCode uses a filtered version of the [OpenStations station list](https://github.com/niftyopen/OpenStations), licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

### Assisted Station Import

Select **Station homepage** in the directory picker or run `dj find-station --directory homepage url HOMEPAGE`. Choose an audio or playlist link explicitly published by the page, then preview and review it as a station candidate. The app reads the HTML and leaves page scripts alone.

Select **External catalog** to browse a portable version 1 station catalog before importing a result. Enter a local path or public URL in the location field, optionally followed by ` | ` and a filter. Set `DJ_MORSECODE_STATION_CATALOG` to reuse a catalog with the name field.

The review can propose an ICY homepage, a codec, a bitrate, and a possible backup from results with a matching name and stream host. Review the evidence and toggle each proposal separately with `h`, `l`, `i`, or `b`.

Preview a station from a single HTTP(S) stream URL:

```bash
go run ./cmd/dj import-station https://example.com/radio
```

The importer uses the advertised stream name and genre. Add a homepage URL as a second argument to include its title and description. The review shows evidence for each proposed value, including matches to the catalog’s tags, moods, and contexts. The hostname supplies the initial name when the stream gives none.

Edit fields individually with `n` (name), `g` (genre), `a` (tags), `m` (moods), `c` (contexts), or `y` (energy). Enter keeps the current value for that field. Clear classification fields with `-`. Press `s` to save or Enter at the main review to discard. The catalog stores the original URL and the evidence for the accepted values.

To connect an optional external classifier, set `DJ_MORSECODE_STATION_CLASSIFIER` to an executable. It inherits only the executable path, locale, and temporary-directory environment settings. It receives one JSON object on stdin with `Evidence` (an array of `Source` and `Text` pairs), `Taxonomy` (allowed values by field), and `EnergyRange`. It returns JSON keyed by `genre`, `tags`, `moods`, `contexts`, or `energy`, plus `name` for an optional station name. Each field is an array of objects such as `{"Value":"Ambient","Evidence":0}`. `Evidence` is the zero-based index of the supporting input item, and energy is a string from `"1"` to `"5"`. The review shows suggested and current names together. Press `u` to use the suggested name. Set `DJ_MORSECODE_SAMPLE_STATION=1` to sample distinct ICY artist–title pairs for up to ten seconds. The review flags samples with fewer than two pairs and shows which observations support genre and tag suggestions. Structured homepage descriptions and genres from station or broadcast-service JSON-LD carry their own provenance, and competing catalog genres are shown for review.

Set `DJ_MORSECODE_ENRICH_STATION_SAMPLE=1` to collect an ICY sample and check up to three tracks against MusicBrainz. With `LASTFM_API_KEY` set, track-level tags for confirmed matches can support catalog suggestions, with the recording link retained in the evidence. Press `r` in the station editor to refresh its classification. Compare one field at a time, press Space to accept suggestions, then review and save under the existing station ID.

### Favorite Stations

Choose **Tune a station** from Home, or press `t` then `s`. Highlight a station and press `f` to toggle its star without tuning it.

Choose **Favorite stations** from Home, or press `t` then `f`, to open your saved list. Press `Enter` to tune or `f` to remove the highlighted favorite. Favorites are stored by station ID in the local user config directory and survive a restart.

### Hidden Stations

Press `d` on a highlighted station in the picker, or `c` then `d` while a station is playing, to toggle whether it is hidden. Hidden stations stay out of the regular picker, favorites list, and automatic selection. Open the hidden list with `t`, then `d`, and press `d` to unhide a station.

### Source Media

DJ MorseCode plays local audio and curated YouTube media through mpv. Both appear in listening history and can be replayed from an entry’s details. YouTube playback is audio-only.

Set `DJ_MORSECODE_MUSIC_DIR` for a single folder or `DJ_MORSECODE_MUSIC_ROOTS` for named libraries before launch. Open **Local music** from Home or press `t`, then `l`. The picker lists supported files in the configured folders and their subfolders. Press `/` to search paths, artists, albums, and titles. Tag search uses `ffprobe` when installed. The cached index appears while files are checked in the background. Press `r` for a full rescan and Enter to play. The local library also supports M4B audiobooks. Press `p` on a book with a saved position to resume, or press `e`, then `h` while it plays to browse and jump to embedded chapters. Press `A` to queue the selected album or `F` to queue the selected file’s folder. Groups use disc and track numbers when available, with path order as the fallback. Local playback uses embedded artist and title metadata when available and falls back to the filename for the title.

Press `a` in the local or YouTube picker to queue the highlighted item. Open **Media queue** from Home or press `t`, then `q`. Press Enter to start the queue, `[` or `]` to move a highlighted item, and `d` to remove it. The next available item plays when finite media ends. Stop returns Home and retains the upcoming queue. The queue restores in order on the next launch and starts when you select it and press Enter. From the queue, press Tab to see skipped items and why they failed. Press `r` to return a selected item to the upcoming queue or `d` to remove it. Press `s` in the upcoming queue to save a named list. Press `b`, then Enter on a saved list, to review unavailable items before appending with `a` or replacing upcoming items with `r`. In the saved queue list, press `/` to search, `r` to rename, or `d` to review deletion.

Set `DJ_MORSECODE_NAVIDROME_URL` and `DJ_MORSECODE_NAVIDROME_API_KEY` to connect one [Navidrome server](https://navidrome.org/docs/developers/subsonic-api/#api-keys). Create the key under **Players & API keys** in Navidrome. Use HTTPS for a remote server. Choose **Navidrome** on Home or press `t`, then `n`. Enter a search, then press Enter to play a track, open an artist’s albums, or browse an album’s tracks. Press `a` to queue a track or an album. History and Saved Tracks can replay items while connected to the same server.

For [Jellyfin](https://jellyfin.org/docs/), set `DJ_MORSECODE_JELLYFIN_URL`, `DJ_MORSECODE_JELLYFIN_USERNAME`, and `DJ_MORSECODE_JELLYFIN_PASSWORD` for a user with access to your music library. A server URL can include a base path. Use HTTPS unless the server is on loopback. Choose **Jellyfin** on Home or press `t`, then `j`, to search music, browse artists and albums, or queue tracks. Playback uses the original audio and can be replayed from history or Saved Tracks when connected to the same account. Credentials and access tokens are supplied at runtime and kept out of saved items and mpv URLs.

Choose **Music links** on Home to keep Spotify and YouTube Music track, album, and playlist links. Press `a` to paste a share link and optionally name it. Press `/` to filter saved links by text, Tab to cycle providers, and `f` to cycle item types. Press `r` to rename, Enter to open in the browser, or `d` to remove a link. Press `w` to preview a browser search, then Tab to choose Spotify or YouTube Music. Use `e`, then `w` in Now Playing, or `w` on a track in History details or Saved Tracks, to prefill artist and title. In Music Links, press `b` to paste one share link per line or press Tab to load a text file. Review duplicates and unsupported links, use Space to select, then press `s` to save.

Set `DJ_MORSECODE_APPLE_MUSIC_DEVELOPER_TOKEN` to include Apple Music songs and albums in unified search. Set `DJ_MORSECODE_APPLE_MUSIC_STOREFRONT` to a two-letter country code when you want a catalog other than the default `us`. Press `/` to search and Enter on an Apple Music result to open its official page in your browser. [Apple Music developer tokens](https://developer.apple.com/documentation/applemusicapi/generating-developer-tokens)

While finite media is playing, press `c`, then Left to skip back 15 seconds or Right to skip forward 30 seconds. For items at least two minutes long, progress is saved after 15 seconds. Press `p` in the history entry details or podcast episode list to resume.

### Live news and talk

Choose **Live news & talk** on Home or press `t`, then `w`. The picker includes WNYC and KQED and other catalog stations tagged news, talk, or spoken word. Now Playing shows a program and presenter when the station supplies them.

### Podcasts

Choose **Podcasts** on Home or press `t`, then `p`. Press `f` to follow a show by its RSS URL, Enter to open its episodes, and `a` to queue an episode. In an episode list, pressing Enter starts from the beginning and `p` resumes a saved position. Press `r` to refresh the feed or `d` on a show to unfollow it. Episodes show a saved status of Unplayed, In progress, or Finished. Playback sets In progress and natural completion sets Finished. Press `m` to cycle the status manually. Press `s` on an episode to download it or review removal of its local copy. Press `o` on the Podcasts screen to browse downloads and see disk usage. Downloaded episodes retain their original positions, statuses, and moments. The offline manager shows transfer progress and disk usage. Press `P` to protect an episode or `x` to review cleanup. Set `DJ_MORSECODE_OFFLINE_BUDGET_MIB` to change the 4 GiB default. In Podcast Inbox, use Tab, `v`, and `t` to filter, Space to select episodes, and `M`, `A`, or `S` to mark finished, queue, or download the selection.

Press `n` in the show list for Podcast Inbox. It initially shows dated, unfinished episodes newest first and uses cached results while followed feeds refresh. Select **Continue listening** on Home to browse and resume in-progress episodes and audiobooks.

While a podcast or M4B audiobook plays, press `e`, then `s` to cycle the saved speed through 1×, 1.25×, 1.5×, 1.75×, and 2×. Press `e`, then `h` for chapters. Highlight a chapter and press Enter to jump to it.

During an episode, press `e`, then `p`, to open a publisher-provided transcript. The reader supports WebVTT, SRT, media-time TTML, Podlove XML, Podcast Namespace JSON, HTML, and plain text. HTML transcripts can follow playback and seek when the publisher provides cue times. Use the arrow keys to read ahead and `f` to return to the current cue in a timed transcript. Press `/` to search, `n` or `N` to move through matches, or Enter to jump to a timed result. The reader tries other supported versions if the preferred one is unavailable or unreadable. Press `v` to switch versions when the publisher supplies alternatives. Press `b` in a timed transcript to save the current cue or selected search match as a named moment. The cue text supplies the editable name. Press Tab to cycle speakers when the publisher provides labels. Search, seek, and bookmarks continue to use the filtered cues.

While a podcast or audiobook plays, press `e`, then `m` for **Saved Moments**. Press `a` to name the current timestamp. Select a moment and press Enter to jump to it. You can also open moments with `m` from the item’s listening history details and start playback at the saved timestamp after a restart. Choose **Saved moments** on Home to search across episodes and books by moment name, title, or show. Press `e` to rename or retime a moment or `d` to review deletion.

**Continue listening** on Home lists in-progress podcasts and audiobooks with their saved positions. Press `Ctrl+T` to see or set the sleep timer. Choose a duration, the end of the episode or book, or the end of the current chapter after opening Chapters.

## Search and Discovery Recap

Press `/` from Home or Now Playing to search stations, indexed local music, Navidrome, Jellyfin, followed podcasts, and listening history. Results display their source as they arrive. Cached local matches appear first while the folder refreshes in the background. Press `Ctrl+K` from Home or Now Playing to search and run commands. Press Tab while entering a query to select a source. **Local only** searches the station catalog, listening history, and configured local files without sending the query to remote providers. Press Enter to tune, play, or open a result, `a` to queue a playable item, and `d` for details.

After a search, press `r` to see source-by-source results and failures. Select a failed source and press Enter to retry it. Esc returns to the same result row.

Select **Discovery recap** on Home for stations first heard in the past week, recently saved tracks, and sourced DJ Notes on newly qualified plays with an accepted recording match. Use Enter to open or play an entry, or `l` to explore related tracks when available.

### Programming and library options

- Press `H` on Home to pin, reorder, or hide launch actions. Use the command palette with `Ctrl+K` to find hidden actions and settings.
- Start the media queue during radio to take an interlude. Once the queue ends, **Resume radio** on Home returns to the station or programmed selection. Stop and the sleep timer clear that return.
- Press `e` in DJ Set to edit stage durations, energy ranges, and station collections. The builder previews candidate stations. **Discovery variety** in the command palette configures station repeats and selection bias. **Audio leveling** has separate strengths for radio, music, and spoken word.
- Set `DJ_MORSECODE_MUSIC_ROOTS` to a JSON object such as `{"music":"/Volumes/Media/Music","books":"/Volumes/Media/Books"}`. Keep the library IDs when changing paths. `DJ_MORSECODE_MUSIC_DIR` continues to serve the original library and its existing bookmarks.
- Use `dj queue-import-m3u8 FILE NAME` or `dj queue-export-m3u8 NAME FILE` to exchange local tracks with another player. **Smart queues** saves rules and previews the resulting queue before replacing upcoming items.
- Use `dj library-editions all QUERY` to compare releases across local music and configured Jellyfin or Navidrome libraries. Open a single named remote library with `--library ID`.
- In the station editor, use `g` to set a public schedule URL. The **Radio show guide** reads JSON with `TimeZone` (an IANA name), `UpdatedAt` (RFC 3339), and `Programs` with `Title`, `Description`, `Start`, and `End` (RFC 3339 times). The entry appears in the command palette.
- In the M3U feed screen, press `Ctrl+E` to switch to a portable catalog. Review it and press `b` to remember the source or `s` to apply selected changes. Run `dj catalog-history` to review recent edits and selectively restore prior values.

## Portable listening state

Use `dj catalog-export FILE` to export custom stations and edited built-in entries, including their IDs, endpoints, tags, and provenance. Use `dj catalog-import FILE` to review additions and field changes. Identical entries are skipped, and station IDs stay stable when an approved update replaces a local record. Run `dj catalog-undo` to review and undo the most recent catalog change.

Use `dj state-export FILE` to save favorites, pinned intents, Saved Tracks, the upcoming queue, resumable positions, named Music Links, named DJ Sets, hidden stations, Less like this feedback, named queues, Saved Moments, personal DJ Notes, station collections, Music Links collections, and DJ Set recaps. Import previews name conflicts and keeps existing local sets. Existing links keep their local labels when you import a backup. Local audio paths are stored relative to their library. Named roots resolve by library ID and legacy items use `DJ_MORSECODE_MUSIC_DIR`. Entries requiring credential-bearing URLs are omitted. Use `dj state-import FILE [--map FILE]` to review and merge a backup, then restart the app. For podcast subscriptions, use `dj opml-export FILE` and `dj opml-import FILE`. Exports create a private file and require a new filename.

Use the printed import ID with `dj state-undo-saved-tracks IMPORT_ID` to undo newly imported saved tracks while preserving later listening history and edits. The user manual covers destination previews and reversible migrations. [User manual](docs/USER-MANUAL.md)

## Autonomous Sessions

Choose **DJ Set** on Home to preview a vibe and a 15-, 30-, or 60-minute set. Its three stages warm up, peak, and cool down within the vibe’s energy range. The default stages can fall back to a station that fits the vibe when an exact energy is unavailable. Custom stages use their configured energy range and collection, and the set ends if a custom stage cannot continue with an eligible station. The set ends at the previewed duration. Press `1`, `2`, or `3` to cycle a stage’s energy, `s` to name and save the set, or `b` to pick a saved set and preview it before starting. Use `e` to edit custom stages and `r` for recaps and retuning. An in-progress set is checkpointed every ten seconds and when the app quits. Select **Resume DJ Set** on Home to restore its stage and remaining time, using the saved station when eligible. Time spent outside the app does not count toward the set.

Vibe, mood, and genre selections create an active session intent.

During an active session, DJ MorseCode:

1. Finds stations matching the requested criteria.
2. Avoids the currently playing and recently tuned stations when possible.
3. Introduces controlled variety among eligible stations.
4. Remembers successful station transitions.
5. Rotates to another appropriate station after the configured dwell interval.
6. Preserves the original listening intent across rotations.

Manual next behavior uses the same selection machinery as automatic rotation.

### Stream Recovery

Internet radio is messy.

Streams disappear, stall, redirect, buffer, and occasionally just decide today is not their day.

DJ MorseCode treats a requested tune as pending until playback is observed. If the stream remains idle beyond the grace period, that station is excluded for the current programmed session and DJ MorseCode selects another station satisfying the same intent.

Resolved or redirected stream URLs do not erase the identity of a station DJ MorseCode explicitly requested.

If a confirmed station drops, the DJ waits through a short idle grace period and tries its remaining endpoints. A recovered stream keeps the same station and listening visit. If the backups run out, a programmed session chooses another eligible station. A manually selected station stops after exhausting its own endpoints. Stop and accepted station changes cancel pending recovery.

Failed tune attempts are not added to listening history.

Press `l` in the station picker or **Why This Station** to toggle **Less like this**. It reduces the station’s weight in programmed choices. You can still tune it from the picker.

## Station Health

Press `e` on a station in any health view to compare configured endpoints and their latest outcomes. Press `p` to preview the selected endpoint, `[` or `]` to move it, and Enter to review the order before saving.

Open Station Health with `i`, then `s`. The Warnings filter shows stations after five consecutive failed tune attempts. Press Tab to cycle through Warnings, All, and Unobserved. Press `/` to search by name, ID, genre, or tag. The view shows the failure count and the latest failure time. A confirmed tune clears the warning. Programmed selection first tries other eligible stations for 30 minutes after a flagged station’s most recent failure. Manual tuning remains available, and the cooldown is shown in Station Health. Highlight a station to see its three latest outcomes and press Enter to retry it.

Press `r` on a flagged station to enter a replacement primary URL. Enter checks the HTTP response. Review the result, then press Enter again to save or Esc to discard. The replacement keeps the station ID, favorites, history, and backup endpoints. Retry to confirm playback and clear the warning.

In the All and Unobserved filters, the selected station shows its configured endpoints and their latest outcomes where available. Press `p` to select a backup, check it for audio, and preview the new order. Save to make the verified backup primary and retain the former primary as the first backup.

Press `d` to review stations with matching configured endpoints. In that view, `r` checks for shared redirect destinations. Groups show endpoints, favorite status, and the last confirmed listen. Select a station and press `h`, then `y` to hide it while keeping its identity, favorite, and history. Press `m` to review reconciliation using the selected station as primary. Existing station IDs still resolve and distinct endpoints become backups.

Tune and endpoint outcomes persist across launches in the same local file as listening history. Each accepted tune that remains idle past the grace period contributes one failure. A paused tune gets a fresh grace period on resume.

## Listening History

DJ MorseCode keeps chronological listening history across launches. Press `x` in Listening History to export the current search and entry-type filter to a new CSV or JSON file. Stream URLs and local library paths are omitted. Home shows up to three recent entries, newest first. Press `h` there to open the full history, or use `i`, then `h` while listening. The view opens at the newest entries and groups them by local day. Scroll with the arrow keys or `j` / `k`. Press Tab to cycle through all entries, stations, radio tracks, and media. Press Enter on an entry to see its source and available provenance. Press `r` there to retune the originating station or replay available local and curated media.

Open Listening Sessions with `i`, then `u`, to see station visits, qualified radio tracks, and finite-media plays by app launch. Session summaries use records created after this feature was added.

Listening history is derived from successful playback evidence rather than navigation state:

- confirmed radio station tunes become station entries
- explicitly played source media become media entries
- radio tracks become track entries after 30 seconds of verified audible playback in one airing
- revisits are preserved chronologically
- failed tune attempts are excluded

Radio station back/forward navigation maintains its own browser-style history and cursor. Navigating through previous stations does not redefine listening history.

Raw station, playback, and source-media observations remain available separately for the current session. Press `p` in History for privacy controls. Press `Ctrl+R` there to preview and save optional retention windows by entry type. Use `Ctrl+P` there to pause recording for this launch. Select an inclusive date range and entry type, then preview and confirm to delete matching listens.

Saved listening history lives in `dj-morsecode/listening-history.jsonl` under the user config directory, such as `~/Library/Application Support` on macOS or `~/.config` by default on Linux.

Radio track entries include the artist, title, and station and use the time the counted listening began. The timer pauses during silence, buffering, pauses, and gaps in usable metadata. Switching stations, retuning, changing tracks, or encountering a recognized ad, station ID, or program ends the airing. A later airing can qualify again.

### Search, Trends, and Saved Tracks

- In history, press `/` to find an artist, track, or station. Use `from:YYYY-MM-DD` and `to:YYYY-MM-DD` for inclusive local dates. Press Enter to apply the search. The existing entry-type filter still applies.
- Press `i`, then `t`, for Listening Trends. Tab switches between 7 and 30 calendar days. Top stations use confirmed tune counts, top artists use qualified radio listens, and discoveries count stations first confirmed in the selected period.
- Press `e`, then `b`, in Now Playing or `f` in a track’s history details to save it. Open Saved Tracks from Home or with `i`, then `b`. From that list, press `l` for related tracks or `d` to remove a bookmark. Press `f` to find exact artist and title matches in configured local music, Navidrome, and Jellyfin. Press `s` on a playable match to attach it to the original bookmark. Press `F` in Saved Tracks to view approved copies, `P` on a copy to make it primary, or `D` to remove an alternate. For entries saved with a playable source, press Enter to play or `a` to queue.

### Why This Station?

Press `i`, then `w`, to see why a station was picked. Normal programmed selections show the matched criteria, recency handling, and the preference signals that affected the draw. Repeated qualified listens on other stations can give a small boost to a shared genre or tag, including on stations you have never tuned.

Home can suggest a vibe or mood you’ve explicitly picked on at least two different days in the same six-hour part of the day over the last 90 days. Select the suggestion to start playback.

## Playback Inspector and DJ Notes

In Track Context, press `i` to import a local LRC file. Preview the track and lyrics, use the arrow keys to adjust the timing by 250 ms, and press `s` to save the override. Open the same dialog and press Ctrl+R to review removing the import.

Run `dj dj-note-candidates` to rank recurring qualified radio recordings for story research. The report links accepted recordings to MusicBrainz, identifies existing curated stories, and flags unknown recordings for identity and source review.

Open the live inspector with `i`, then `p`. Press `x` there to save a redacted diagnostic report. Use `i` then `d` to check provider connections. The live Inspector shows the requested and confirmed playback entries, mpv transport state, current path, metadata, latest tune outcome, and lyric and enrichment state. Recent endpoint events show the requested URL, which endpoint played, and whether a failure happened during startup, active playback, or recovery.

Now Playing can briefly show a note about a station you last heard at least seven days ago or a confidently matched recording. Track notes can feature a sourced story, a MusicBrainz guest credit, a recording location, a sample or cover, or a matched release and year. Notes share an eight-second display and a 30-minute cooldown. Open Track Context with `e`, then `t`, to read the track notes and see their sources. On a confirmed MusicBrainz recording, press `n` in Track Context to draft a personal note, add a source URL, and preview it before saving locally. Open **DJ Notes** on Home to search personal notes and sourced stories from listening history. Press Enter to inspect a note, `e` to edit a personal note, or `d` to review its deletion. Press Tab to cycle From Demo to Record and Recorded Together.

## Lyrics

For user-managed lyrics, put `Artist - Title.lrc` files in the `dj-morsecode/lyrics` directory under your user config directory, or point `DJ_MORSECODE_LRC_DIR` at another directory. Matching local files take priority over the cache and LRCLIB, and playback identifies them as `LOCAL LRC`.

DJ MorseCode supports plain and synchronized lyrics. Track Context shows the format and whether the lyrics came from a user-managed LRC file, the local LRCLIB cache, or a live LRCLIB lookup.

The current lyric path includes:

- locally cached lyrics
- LRCLIB lookup
- persistent LRCLIB results in the DJ MorseCode cache
- synchronized timeline cues when available

Lyrics are enrichment, not a playback requirement.

Missing lyrics never prevent the music from continuing.

If LRCLIB yields no lyrics for a playing Jellyfin track, DJ MorseCode can use lyrics attached to that exact Jellyfin library item. Track Context identifies the source.

## Metadata and Enrichment

Playback identity can be enriched independently of the playback source.

Current enrichment and context sources include:

- MusicBrainz recording identity and release metadata
- Last.fm contextual tags
- LRCLIB lyrics

Press `e`, then `t`, for **Track Context**, including recording match status, release details, and track and artist tags with their providers. A profile for the lead credited artist can show MusicBrainz’s disambiguation, associated area, and available dates. Available recording credits include featured artists, producers, and mixers. A verified group formation year can also appear as a DJ Note. Press `x` in Track Context to reject an LRCLIB match for the current artist, title, album, and duration. User-managed LRC files take precedence. Press `a` in Track Context to review alternate LRCLIB results by album and duration. Enter saves the chosen lyrics for the current version. Press `r` to undo a rejection or `c` to browse recording credits and open a collaborator’s MusicBrainz profile.

With `LASTFM_API_KEY` set, press `e`, then `r`, in Now Playing or `l` in a track’s history details for **Related Tracks**. The view lists titles, artists, and Last.fm URLs when available.

Provider results are translated into application-domain models before they reach the UI.

Enrichment is asynchronous and must never block playback.

## Media Sources

DJ MorseCode separates media identity from playback transport.

Current source capabilities include:

- built-in radio stations
- M3U playlist parsing and station proposals
- Last.fm similar-track discovery
- curated YouTube video playback

A source may provide catalog entries, discovery results, provenance, or playable media identity without becoming the playback engine itself.

mpv remains the playback engine.

## Station Intelligence

Stations carry semantic metadata used by the selection engine:

- Genre
- Tags
- Moods
- Contexts
- Energy

Matching determines which stations are appropriate for an intent.

Selection then considers navigation history, recent stations, and failed stations before choosing among eligible candidates.

This keeps the decision process deterministic where rules matter and varied where multiple answers are equally valid.

## Architecture

At a high level:

```text
                    User Intent / Selection
                             |
                 +-----------+-----------+
                 |                       |
                 v                       v
          Radio Programming        Source Catalogs
                 |                       |
                 v                       v
          Station Selection         Media Identity
                 |                       |
                 +-----------+-----------+
                             |
                             v
                           Player
                             |
                             v
                            mpv
                             |
                 +-----------+-----------+
                 |                       |
                 v                       v
              Playback              Observations
                 |                       |
                 v              +--------+--------+
             Enrichment          |                 |
                                 v                 v
                           Diagnostics       Listening History
```

DJ MorseCode owns intent, source identity, programming decisions, enrichment, observations, and listening history.

mpv owns media transport and audio playback.

The source layer describes what media is and where it came from without prescribing how it is played.

The observation layer records runtime evidence.

The history layer derives meaningful listening chronology from that evidence.

`radio.History` is a separate browser-style navigation model for station back/forward controls.

Bubble Tea owns the terminal interaction model.

See [ARCHITECTURE.md](docs/ARCHITECTURE.md) for the detailed architecture.

## Development

Format:

```bash
gofmt -w ./cmd ./internal
```

Test:

```bash
go test ./...
```

Vet:

```bash
go vet ./...
```

Release sanity check:

```bash
go test ./...
go vet ./...
git diff --check
```

Run:

```bash
go run ./cmd/dj
```

Useful inspection commands also live under `cmd/` for focused MusicBrainz, Last.fm, and LRCLIB diagnostics.

## Project Status

DJ MorseCode currently provides a complete terminal-first listening loop centered on discovery.

Recent additions include radio interludes, editable Home layout, custom DJ Set stages and recaps, station guides, reviewed catalog history, multiple local music folders, smart queues, the podcast inbox, offline download management, and incremental history checkpoints. The [user manual](docs/USER-MANUAL.md) covers current workflows.

The implemented foundation includes:

- managed mpv lifecycle
- audio-only playback
- curated internet radio
- direct station tuning
- vibe-based programming
- mood-based programming
- genre-based programming
- persistent session intent
- history-aware station selection
- browser-style station back/forward navigation
- controlled selection variety
- manual and automatic station rotation
- redirected-stream reconciliation
- failed-stream recovery
- provider-neutral media identity and provenance
- M3U playlist ingestion and station proposals
- Last.fm media discovery
- curated YouTube audio playback
- MusicBrainz and Last.fm enrichment
- runtime station, playback, and media observations
- chronological listening history across sessions
- synchronized lyric support
- persistent lyric caching
- tmux-friendly terminal UI

Future directions live in [ROADMAP.md](ROADMAP.md).

## License

DJ MorseCode is available under the [MIT License](LICENSE).


For a guided start, run `dj setup`. The manual covers configuration, recovery snapshots, scheduled DJ Sets, local and remote libraries, and catalog maintenance. [User manual](docs/USER-MANUAL.md)
