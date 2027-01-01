# DJ MorseCode User Manual

DJ MorseCode plays internet radio, local music, podcasts, and other media in a terminal. Start with a station or choose a vibe, mood, or genre and let the DJ program the session.

- [Build and install](#build-and-install)
- [Get around](#get-around)
- [Listen to radio](#listen-to-radio)
- [Manage stations](#manage-stations)
- [Play and discover media](#play-and-discover-media)
- [Manage queues](#manage-queues)
- [Listen to podcasts and audiobooks](#listen-to-podcasts-and-audiobooks)
- [Use listening history and Saved Tracks](#use-listening-history-and-saved-tracks)
- [Open lyrics, track context, and DJ Notes](#open-lyrics-track-context-and-dj-notes)
- [Back up and move your state](#back-up-and-move-your-state)
- [Troubleshoot](#troubleshoot)
- [Environment settings](#environment-settings)
- [Command-line reference](#command-line-reference)

## Build and install

Use a macOS or Linux terminal with Unicode support and mpv on your `PATH`. Install yt-dlp for curated YouTube audio, and FFmpeg for the `ffprobe` utility that indexes local music tags. Internet services require network access. Downloaded episodes and local files can be played offline.

On macOS with Homebrew:

```bash
brew install mpv yt-dlp ffmpeg
```

On Debian or Ubuntu:

```bash
sudo apt install mpv yt-dlp ffmpeg
```

### Build from source

Install the Go version in [go.mod](../go.mod), currently Go 1.26.12. Clone the repository, build the binary, and run the dependency check:

```bash
git clone https://github.com/morsecodemedia/dj-morsecode.git
cd dj-morsecode
go build -o dj ./cmd/dj
./dj doctor
./dj
```

For a user-local install:

```bash
mkdir -p "$HOME/.local/bin"
install -m 755 ./dj "$HOME/.local/bin/dj"
export PATH="$HOME/.local/bin:$PATH"
dj
```

Put the `PATH` line in your shell startup file to keep it across new terminals. To try the source without installing, run `go run ./cmd/dj`.

### Install a release archive

When a binary release is available, choose the matching archive on the [GitHub Releases page](https://github.com/morsecodemedia/dj-morsecode/releases). Archive names use `darwin` for macOS and `linux` for Linux. Choose `arm64` for Apple Silicon or 64-bit ARM and `amd64` for 64-bit Intel or AMD. Check your platform with `uname -s` and `uname -m`.

Download the archive and the release’s `SHA256SUMS`. Run `shasum -a 256 ARCHIVE.tar.gz` on macOS or `sha256sum ARCHIVE.tar.gz` on Linux, substituting the downloaded filename. Compare the result with that file’s entry in `SHA256SUMS`. Extract with `tar -xzf ARCHIVE.tar.gz`, install the extracted `dj` using the user-local install above, and run `dj doctor`. Each archive includes this manual. The release workflow checks each archive on its target platform by installing it, running Doctor, playing a silent local fixture through mpv, and confirming clean shutdown.

If the release includes artifact attestations, verify the archive and its adjacent CycloneDX inventory before installation. Run these commands with GitHub CLI and the actual filenames.

```sh
repo=morsecodemedia/dj-morsecode
workflow="$repo/.github/workflows/release.yml"
gh attestation verify ARCHIVE.tar.gz -R "$repo" --signer-workflow "$workflow"
gh attestation verify ARCHIVE.cdx.json -R "$repo" --signer-workflow "$workflow"
gh attestation verify SHA256SUMS -R "$repo" --signer-workflow "$workflow"
```

The release smoke test compares the dependency inventory inside the archive with the separately published file. [GitHub CLI attestation verification](https://cli.github.com/manual/gh_attestation_verify)

## Get around

Keys are contextual and case-sensitive. In this manual, **c then p** means press and release `c`, then press `p`. **Ctrl+K** means press the keys together.

| Keys | What they do |
| --- | --- |
| Up or Down, or `k` or `j` | Select a row in most lists |
| Enter, Esc | Select or go back |
| `?`, Ctrl+K | Open contextual keyboard help or search the command palette |
| `/` from Home or Now Playing | Search configured sources |
| `c`, `t`, `e`, `i` | Open Controls, Tune, Enhancements, or Info |
| `c` then `p`, `m`, or `s` | Pause or resume, mute or unmute, or stop and return Home |
| `c` then `v`, then Up or Down | Adjust volume |
| `c` then Left or Right | Seek finite media back 15 seconds or forward 30 seconds |
| `i` then `f` | Open compact Follow Mode. Esc returns to the normal view |
| `q` from Home or Now Playing | Sign off and shut down the mpv process that DJ MorseCode started |

The footer shows actions available in the current view. On Home, press uppercase `H` to customize launch actions. In that editor, use `[` and `]` to reorder, `p` to pin the highlighted action to the top, Space to hide or show it, `r` to reset, and `s` to save. Use Ctrl+K to find an action you hid from Home.

Open **Audio leveling** in the command palette to set Off, Gentle, or Strong separately for radio, music, and spoken word. The setting persists across launches. Open **Listening profiles** with Ctrl+K. Press `a` to name and save the current Home layout, discovery variety, audio leveling, and spoken-word speed. Select a profile and press Enter to apply it for this launch.

## Listen to radio

### Tune and organize stations

- Choose **Tune a station** on Home or press `t` then `s`. Search with `/` and tune with Enter.
- Press `f` on a station to toggle its favorite marker. **Favorite stations** is on Home and under `t` then `f`.
- Press `d` in the station picker to hide a station. Restore it from **Hidden stations** under `t` then `d`. Press lowercase `l` to toggle **Less like this**, which lowers its programmed selection weight.
- Open **Live news & talk** on Home or press `t` then `w` for spoken-word stations.
- In **Station collections** on Home, press `a` to create or `e` to edit. Search for stations, select with Space, and press `s` to save. Enter on a saved collection starts a programmed session limited to its members.

### Program a session

Choose a vibe for the kind of session you want, a mood for its feel, or a genre for its musical range. Press `f` in the vibe or mood picker to pin a choice. Home lists pinned choices and can suggest a vibe or mood based on past selections around that time of day. **Resume Last Session** restores a previously confirmed programmed selection and rechecks station eligibility.

| While listening | Action |
| --- | --- |
| `c` then `b` or `n` | Move back or forward through station navigation. Next can choose another programmed station |
| `c` then `k` | **Keep Cookin’** selects another station within the active program |
| `c` then `e` | **Encore** finds a similar station in the same genre |
| `c` then `r` or `g` | **Surprise Me** favors less recently heard matches. **Go Deeper** favors less-heard related stations |
| `c` then `x` | **Take Me Sideways** tries a different genre at nearby energy |
| `c` then `[` or `]` | **Cool It Down** or **Go Harder** changes intensity once the next station confirms |
| `i` then `w` | **Why This Station** shows matched criteria, recency, and applicable preference signals |

Open **Discovery variety** with Ctrl+K to change the recent-station repeat window and favor favorites, unfamiliar stations, or a balance. Hidden stations and stations that failed during the current program are excluded from automatic choices. When a programmed rotation comes due, the app waits for a recognized song change or the start of a show for up to two minutes. Manual Next and stream recovery proceed immediately.

### Run a DJ Set or check a show schedule

Open **DJ Set** on Home, choose a vibe and a 15-, 30-, or 60-minute base duration, and preview the warm-up, peak, and cool-down stages. Press `1`, `2`, or `3` to cycle a stage’s target energy. Press `e` to set stage-specific lengths and energy ranges or assign a station collection. Tab changes the stage in the editor. Use `s` to name and save the set, `b` to browse presets, or Enter to start. **Resume DJ Set** on Home restores a checkpointed set. Press `r` in the DJ Set builder for recaps and retune a recorded station with Enter.

For a station with a configured public publisher schedule, find **Radio show guide** in the palette. The guide shows Now and Up Next, publisher update time when provided, and the schedule time zone. Use Up and Down to switch stations, Left and Right to select a show, `f` to follow it, `r` to refresh, and Enter to tune. Press `b` for **Followed radio shows**, where you can check the next published airing and tune the station. For KEXP, set the station homepage to `https://www.kexp.org/` or the schedule URL to `https://www.kexp.org/schedule/`. The guide reads KEXP’s published weekly listings in Pacific time. To attach a compatible schedule, press `e` on a station in the picker and edit **Schedule URL** with `g`. See the [schedule configuration example](../README.md#programming-and-library-options).

## Manage stations

### Find or import stations

- Press `t` then `b` to open radio directories. Press Ctrl+P to choose Radio Browser, Icecast / Xiph, OpenStations, combined search, station homepage, or external catalog. Search fields depend on the directory. Select a result with Enter, press `p` to preview audio or stop a preview, edit the proposal, and press `s` to save it.
- For a single known stream, run `dj import-station URL [HOMEPAGE]`. Assisted Station Import explains its genre, tag, mood, context, and other suggestions. Optional ICY sampling and a local classifier provide more evidence. Review the fields before saving. The station editor’s `r` action refreshes classification for an existing station.
- Press `t` then `i` for a local or remote M3U station feed. Select entries with Space, press Enter to review, and press `s` to save. Tab switches to refresh, and Ctrl+R cycles remembered sources. Toggle each proposed add, update, or missing-station removal during review and confirm removals explicitly.
- To remember and refresh portable JSON catalogs, open that same feed screen and press Ctrl+E. Enter a local file or public URL, review the changes, and press `b` to remember the catalog or `s` to apply selected changes. Refresh accepts publisher changes to untouched fields and flags conflicts while preserving your edits. A catalog remembered before the app kept a publisher baseline gets a conservative first review. To browse one without subscribing, choose **External catalog** in the directory picker. Enter a location or `LOCATION | WORDS` in the location field.
- Press `e` on a station from the picker to edit its name, homepage, schedule, tags, primary, or backups. Press Enter to review and `s` to save. Use `dj catalog-history` to preview reverting selected fields from recent changes or `dj catalog-undo` to review undoing the latest change.

### Repair stations and reconcile duplicates

Open **Station Health** with `i` then `s`. Tab switches between Warnings, All, and Unobserved. Search with `/` and retune with Enter. Five consecutive failed attempts trigger a warning. A confirmed tune clears it. For 30 minutes after the last flagged failure, programmed selection first tries other eligible stations.

- Press `e` to compare endpoints and outcomes. Preview with `p`, reorder with `[` and `]`, and press Enter to review the new order. Comparison shows recent successful starts, average startup time, and dropouts. When enough results favor a backup, `u` opens a promotion review.
- Press `r` to check and review a replacement primary URL. Lowercase `p` on the health list can verify and promote a configured backup.
- Press `d` for duplicate review, then `r` there to compare redirects. Use `h` to review hiding a duplicate or `m` to review reconciling a group under the highlighted station. Reconciliation preserves aliases for prior station IDs and retains distinct endpoints as backups.
- Use `dj audit-stations` for a catalog-wide HTTP audit or `dj audit-stations --audio STATION_ID` for an audio probe of one station. [Catalog configuration and classification options](../README.md#user-station-catalog)

## Play and discover media

### Configure sources

| Source | Configuration and use |
| --- | --- |
| Local audio | Set `DJ_MORSECODE_MUSIC_DIR` for one folder or `DJ_MORSECODE_MUSIC_ROOTS` for named folders. Open **Local music** or `t` then `l`. Search with `/` or rescan with `r`. Enter plays and `a` queues. Use `A` for the album or `F` for the folder |
| Navidrome | Set `DJ_MORSECODE_NAVIDROME_URL` and `DJ_MORSECODE_NAVIDROME_API_KEY`. Open it with `t` then `n`. Enter opens an artist, album, or track. Use `a` to queue |
| Jellyfin | Set `DJ_MORSECODE_JELLYFIN_URL`, `DJ_MORSECODE_JELLYFIN_USERNAME`, and `DJ_MORSECODE_JELLYFIN_PASSWORD`. Open with `t` then `j` and browse, search, play, or queue from the configured account |
| Curated YouTube audio | Choose **Play something** or press `t` then `y`. Install yt-dlp. Pick an entry with Enter or queue it with `a` |
| Apple Music catalog | Set `DJ_MORSECODE_APPLE_MUSIC_DEVELOPER_TOKEN` and optionally `DJ_MORSECODE_APPLE_MUSIC_STOREFRONT` (default `us`). Results appear in unified search and open in your browser |
| Spotify and YouTube Music | Open or search in your browser from **Music links** or Track Context. DJ MorseCode saves links and collections for later use |

For named local libraries:

```bash
export DJ_MORSECODE_MUSIC_ROOTS='{"music":"/path/to/Music","books":"/path/to/Audiobooks"}'
dj
```

Keep a library’s ID when moving its root. Older entries from the single-folder setup continue to use `DJ_MORSECODE_MUSIC_DIR`. Use HTTPS for remote library servers. Supply credentials from your local environment or password manager. [Source setup details](../README.md#source-media)

### Search and save browser links

Press `/` from Home or Now Playing. While entering the query, press Tab for a source scope. **Local only** includes stations, local music, and local listening history. Enter tunes, plays, or opens a result. Press `a` to queue playable items, `N` to play an item next, `o` to choose among grouped recording copies when offered, `d` for details, or `r` to inspect source status and retry a failed source. **Discovery recap** on Home revisits recent activity.

Open **Music links** on Home. Press `a` to add a link, `b` to review a batch, `w` to search in a browser, `/` to filter, or Enter to open. Use Tab to filter by provider, `f` by link type, `r` to rename, and `d` to remove a saved link. Press `g` for collections. Use `a` to create, Space to pick links, and `s` to save. Open a collection with Enter and use `x` to export its URLs.

## Manage queues

Open **Media queue** on Home when it has entries, or press `t` then `q`. Enter starts upcoming playback. Use `[` and `]` to reorder, `d` to remove, and Tab for skipped items and their reasons. Press `r` in Skipped to return an item to the queue. The upcoming and skipped lists survive an app restart.

If you start a queue during radio, the station or programmed selection is held for the interlude. **Resume radio** appears on Home when the queue ends. An active DJ Set resumes at the stage and elapsed point where the interlude started. The set clock stays paused during the interlude. Manual tuning, Stop, and the sleep timer clear the pending return.

- Press `N` in local music, a remote library, or discovery to play a selected track next. Use `B` for the local album or `N` on a remote album. The inserted tracks stay in order ahead of the existing queue.
- Press `x` to check the queue. For each unavailable item, `a` cycles approved alternates and `d` marks it Skipped. Enter previews the repairs and `s` applies them. Press `l` on a missing local queue item or `L` from Saved Tracks or History details to find and review a replacement. Saved playback references keep their original positions.
- Press `s` to save a named snapshot or `b` to browse named queues. Enter previews loading a snapshot. Use `a` to append or `r` to replace upcoming playback. Use `r` in the list to rename and `d` to review deletion.
- In the named queue list, press `e` to edit saved contents. Use `/` to find an item to add, `[` and `]` to reorder, and `d` to remove from the draft. Enter opens review and `s` saves the snapshot. The live queue keeps its current contents.
- Press `g` in the queue or search **Smart queues** in the palette. Create a rule with `n`. Choose unplayed local tracks, optionally scoped to a relative folder, or playable Saved Tracks unheard for 30 days. Preview the results before replacing upcoming playback.
- Use `dj queue-import-m3u8 FILE NAME` and `dj queue-export-m3u8 NAME FILE` to exchange named queues containing local tracks. Review availability and skipped entries during import.

## Listen to podcasts and audiobooks

Open **Podcasts** from Home or with `t` then `p`. Press `f` to follow an RSS URL, Enter to list episodes, and `r` to refresh. On the list of subscriptions, `d` unfollows the highlighted show. In an episode list, Enter starts from the beginning, `p` resumes, `a` queues, and `m` cycles the episode status.

- **Podcast Inbox.** Press `n` from subscriptions to refresh followed shows and open the inbox. Use Tab for show, `v` for status, `t` for age, and Space to select episodes. Uppercase `M` marks selections finished, `A` queues them, and `S` downloads them.
- **Downloads.** Press `s` on an episode to download or review removal. Esc cancels an active download. Press `o` from subscriptions to browse offline copies, check storage, and play or resume downloaded episodes. Uppercase `P` protects a copy from batch cleanup. Press `x` to review cleanup of finished, unprotected episodes. Set `DJ_MORSECODE_OFFLINE_BUDGET_MIB` to change the default 4 GiB budget. Downloads also cache the publisher’s transcript and chapters when available. From subscriptions, uppercase `D` cycles automatic downloads for the selected show through off, 1, 3, or 5 recent unfinished episodes. The rule runs during feed refresh and uses the same storage budget.
- **Audiobooks and progress.** Open local M4B files in Local music. Press `p` on an item with a saved position to resume. **Continue listening** on Home lists in-progress podcasts and audiobooks. For items at least two minutes long, DJ MorseCode starts saving progress after 15 seconds. For a book split into M4B files, place its parts in their own folder, select a part, and press `G`. Review the order, then press Enter to play the selected part or `p` to resume the book. Parts advance automatically in tag order when all parts have track tags, or in path order otherwise. Saved Moments retain the part and timestamp.
- **Chapters and speed.** While a podcast or book plays, press `e` then `h` to browse publisher or embedded chapters. Enter seeks to the highlighted chapter. Press `e` then `s` to cycle 1×, 1.25×, 1.5×, 1.75×, and 2×.
- **Transcripts.** Press `e` then `p` for a publisher transcript. Formats include WebVTT, SRT, media-time TTML, Podlove XML, Podcast Namespace JSON, HTML, and plain text. Use `/` to search, `n` or `N` for matches, `v` for another version, and Tab for a speaker filter when available. In a timed transcript, Enter on a match seeks, `f` follows playback, and `b` saves a moment.
- **Saved Moments.** Press `e` then `m`, then `a` to save a named timestamp. Open **Saved moments** from Home to search across items, jump with Enter, rename or retime with `e`, or review deletion with `d`.
- **Sleep timer.** Press Ctrl+T to choose a duration or stop at the end of a playing episode, audiobook, or the current chapter. Open Chapters first to load chapter timing. Use `c` in the timer view to cancel. A timer stop leaves upcoming queue entries available.

## Use listening history and Saved Tracks

Open **History** with `h` on Home or `i` then `h` during playback. Tab filters entry types, `/` searches, and Enter opens details. Use `from:YYYY-MM-DD` and `to:YYYY-MM-DD` for inclusive local dates. In details, use `r` to replay or retune, `a` to queue eligible media, or `p` to resume where available. Listening history keeps confirmed station visits and media plays. A radio track enters history after 30 seconds of verified audible playback in one airing.

| Action | Where |
| --- | --- |
| Export the current search and entry filter to CSV or JSON | `x` in History |
| Pause recording for the current launch | `p` in History, then Ctrl+P |
| Delete listens by date range and type | `p` in History, set the fields, press Enter to preview, and confirm |
| Preview and save automatic retention windows by entry type | `p` in History, then Ctrl+R. Zero days keeps that type indefinitely |
| View 7- or 30-day trends | `i` then `t`. Use Tab to change the range and `m` to switch between counts and measured time |
| View summaries by app launch | `i` then `u` |

Save a track with `e` then `b` during playback or `f` in a track’s history details. Open **Saved tracks** on Home or with `i` then `b`. Use Enter to play, `a` to queue, `l` for related tracks, or `d` to remove the bookmark. Press `f` to find a matching playable copy in configured libraries, and `s` on a match to attach it. Use uppercase `F` to browse attached copies, `P` to make a copy primary, or `D` to remove an alternate.

The time view tallies sampled audible wall time by station and media type, with separate paused and buffering totals. Recording pauses and history privacy settings apply to these measurements.

## Open lyrics, track context, and DJ Notes

- Use `e` then `l` to show or hide lyrics during music playback. Track Context under `e` then `t` shows recording identity, lyric source and format, and available recording notes and credits. Open artist credits with `c` when shown.
- For a local LRC, press `i` in Track Context, enter a file path, preview its text, use Left or Right to adjust timing, and press `s` to save. Ctrl+R in the import dialog reviews removal. You can also keep manually named `Artist - Title.lrc` files in the local lyrics folder. `DJ_MORSECODE_LRC_DIR` overrides that folder.
- Use `a` in Track Context for alternate lyric matches, `x` to reject an eligible match, or `r` to undo a rejection. For a playing Jellyfin track, lyrics attached to that exact server item can serve as a fallback. Track Context identifies the source.
- Use `e` then `r` for Last.fm related tracks, with `LASTFM_API_KEY` configured. Use `e` then `w` for a browser music search from the current track.
- A DJ Note can briefly appear on Now Playing. Open **DJ Notes** from Home to find personal and sourced stories. Tab cycles the library and themed editions, including **From the Label Archives**. Enter opens a story and its source. In Track Context, press `n` on a confirmed recording to draft and preview a personal sourced note. In the library, `e` edits a personal note and `d` reviews deletion. [Enrichment details](../README.md#metadata-and-enrichment)

## Back up and move your state

Use a new output filename for exports. Imports show proposed changes for review. Relaunch DJ MorseCode after an import to load the merged state.

| Move | Commands |
| --- | --- |
| User stations and edited built-ins | `dj catalog-export FILE` and `dj catalog-import FILE` |
| Favorites, pinned intents, Saved Tracks, upcoming items, eligible resume positions, Music Links and their collections, station collections, hidden stations, Less like this feedback, named queues and DJ Sets, DJ Set recaps, Saved Moments, and personal DJ Notes | `dj state-export FILE` and `dj state-import FILE` |
| Podcast subscriptions | `dj opml-export FILE` and `dj opml-import FILE` |
| A named local queue for another player | `dj queue-export-m3u8 NAME FILE` and `dj queue-import-m3u8 FILE NAME` |
| A filtered listening history report | `x` in History, then choose CSV or JSON |

Portable state is a reviewed merge. The preview shows which station references and local files resolve and which media match provider configuration. To map an exported library ID, use `dj state-import FILE --map MAP.json`. A map such as `{"old-library":"new-library"}` points to a configured destination library. The empty ID `""` represents the single-folder configuration. Relative paths must still match under the destination root. The app checks resolution again after confirmation. Portable exports omit provider credentials. History reports are for analysis. Downloaded audio and preferences outside the export list remain in the local app data.

## Troubleshoot

- Run `dj doctor` to check tools and see the config and cache paths. Default app config is `~/Library/Application Support/dj-morsecode` on macOS and `${XDG_CONFIG_HOME:-$HOME/.config}/dj-morsecode` on Linux.
- For connection problems, press `i` then `d` for **Provider connections**. It reports configuration, reachability, authentication, and catalog errors in broad categories. Press `r` to retry.
- For playback problems, press `i` then `p` for the **Playback Inspector**. Press `x` there for a redacted report suitable for sharing. The redacted report includes relative timing for requests, confirmations, timeouts, backup attempts, and recovery. The live inspector includes metadata and paths. Press `i` then `o` to inspect current-session observations.
- When two terminals share app data, playback reads the current queue before advancing. A stale queue or preference edit reports a conflict. Review the updated queue or relaunch to load changed settings. If an item’s progress changed in the other terminal, reopen that item before saving another position.
- If a stream fails repeatedly, check Station Health. If a queued item fails, press Tab in Media Queue and inspect its skipped reason.
- If a key opens something unexpected, press Esc to return, check the current footer, and use `?` or Ctrl+K from Home or Now Playing. Uppercase actions such as `H`, `M`, or `F` use Shift.

## Environment settings

Set variables before starting `dj`. A shell export applies to programs launched from that shell. To make nonsecret settings persistent, add their export lines to your shell startup file.

| Settings | Purpose |
| --- | --- |
| `DJ_MORSECODE_MUSIC_DIR`, `DJ_MORSECODE_MUSIC_ROOTS` | Legacy single local library and named local roots |
| `DJ_MORSECODE_NAVIDROME_URL`, `DJ_MORSECODE_NAVIDROME_API_KEY` | Navidrome server and API key |
| `DJ_MORSECODE_JELLYFIN_URL`, `DJ_MORSECODE_JELLYFIN_USERNAME`, `DJ_MORSECODE_JELLYFIN_PASSWORD` | Jellyfin server and account |
| `DJ_MORSECODE_APPLE_MUSIC_DEVELOPER_TOKEN`, `DJ_MORSECODE_APPLE_MUSIC_STOREFRONT` | Apple Music catalog access and storefront |
| `LASTFM_API_KEY` | Related tracks and Last.fm enrichment |
| `DJ_MORSECODE_LRC_DIR` | Alternate directory for manually managed LRC files |
| `DJ_MORSECODE_OFFLINE_BUDGET_MIB` | Offline podcast storage budget in MiB |
| `DJ_RADIO_CODEC`, `DJ_RADIO_BITRATE` | Prefer streams with matching endpoint codec or bitrate labels |
| `DJ_MORSECODE_STATION_CATALOG` | Default external catalog location when using the name search |
| `DJ_MORSECODE_SAMPLE_STATION`, `DJ_MORSECODE_ENRICH_STATION_SAMPLE` | Set to `1` to opt into ICY sampling or recording enrichment, respectively |
| `DJ_MORSECODE_STATION_CLASSIFIER` | Optional executable that suggests fields for review. See the [classifier contract](../README.md#assisted-station-import) |

## Command-line reference

| Command | Purpose |
| --- | --- |
| `dj`, `dj doctor` | Start the app or check dependencies and paths |
| `dj find-station [--directory PROVIDER] FIELD QUERY` | Search Radio Browser, `xiph`, `openstations`, `iprd`, `all`, `homepage`, or `catalog`. Fields include `name`, `genre`, `country`, `language`, `url`, and `location` depending on provider |
| `dj import-station URL [HOMEPAGE]` | Review a single stream and optional homepage |
| `dj import-m3u FILE`, `dj refresh-m3u FILE_OR_URL` | Review a station feed import or refresh |
| `dj audit-stations [STATION_ID]`, `dj audit-stations --audio STATION_ID` | Check endpoints or run a bounded audio probe |
| `dj catalog-history`, `dj catalog-undo` | Review previous changes or undo the latest catalog change |
| `dj catalog-export FILE`, `dj catalog-import FILE` | Transfer station catalog entries |
| `dj state-export FILE`, `dj state-import FILE [--map FILE]` | Export or review merging portable listening state |
| `dj opml-export FILE`, `dj opml-import FILE` | Transfer podcast subscriptions |
| `dj queue-export-m3u8 NAME FILE`, `dj queue-import-m3u8 FILE NAME` | Exchange named local queues |
| `dj dj-note-candidates` | Rank recurring qualified radio recordings for story research |

## Setup, recovery, and terminal controls

- Run `dj setup` to check dependencies, save a local music folder, and optionally decode a local audio file you select. Environment settings override the saved folder.
- Run `dj doctor --json` for machine-readable dependency, configuration, and provider status with suggested fixes.
- Run `dj recovery-list`, then `dj recovery-restore SNAPSHOT` to compare a snapshot with local settings and review the restore. The app keeps up to eight distinct snapshots of supported configuration files. Snapshots can contain private paths and endpoints. Keep them private.
- Search the command palette for a feature by name or alias. To map a function key from Home or Now Playing, create `shortcuts.json` in the app configuration directory. For example, `[{"Key":"f2","Command":"queue"},{"Key":"f3","Command":"history"}]`.
- Use `u` immediately after removing a queue item or saved track or after creating a profile. The undo window is brief and an intervening change can prevent the undo. Other terminals refresh the shared queue periodically. Saved playback positions refresh while idle.
- In the queue, `{` and `}` move a selected group and `D` removes the group. A group appears when multiple items are queued together.

## Calendar and programmed listening

Open **Show calendar** in the palette to see upcoming airings from supported broadcasters, including KEXP and KUTX. Press `r` to refresh, Enter for details, or `p` to tune. When the publisher is unreachable, the calendar can display timestamped cached listings. In **Followed radio shows**, press `n` to toggle an airing reminder while the app is running. Use `show-reminders.json` for quiet hours, such as `{"QuietStart":"22:00","QuietEnd":"08:00"}` in local time.

Save a DJ Set or listening profile, then add entries to `dj-schedule.json`. Preview upcoming entries under **DJ schedule**. An automatic entry can start while the app is open and idle. It applies at the configured local time.

```json
[
  {"Days":["Fri"],"At":"18:00","Set":"Friday drive","AutoStart":true},
  {"Days":["Sun"],"At":"09:00","Profile":"Sunday coffee","AutoStart":false}
]
```

A saved set can mix radio, named queues, and smart queues across its three stages.

```sh
dj set-stage "Friday drive" 2 queue "Road trip"
dj set-stage "Friday drive" 3 smart "Recently unheard"
dj set-stage "Friday drive" 2 radio ""
```

Use **Programming rules** to choose recovery behavior or exclude a station, genre, or artist for the session. Artist exclusions use prior qualified station metadata. **Rotation preview** shows currently eligible stations. In **DJ Set Recaps**, press `v` to compare earlier runs of the same set or `c` to draft a collection from visited stations.

## Library, podcasts, and listening reports

- Discovery groups copies using recording IDs, ISRCs, or close duration with matching release metadata. Local library polling refreshes the index for additions, removals, and file changes. Review suggested moves under **Batch file relink** before applying them.
- **Smart queues** can combine genre, a duration cap, and a listening-history window. Saved tracks need a playable copy to enter the preview.
- Interrupted podcast downloads can resume if the publisher supports verified byte ranges. In `podcast-cleanup.json`, map the subscribed feed URL to its cleanup rule. For example, `{"https://example.org/feed.xml":{"KeepNewest":3,"MaxAgeDays":45,"FinishedOnly":true}}`. Cleanup previews respect episodes that are playing or protected.
- **Offline transcript search** searches transcripts already downloaded to this device. It supports plain-text speaker labels, including Transistor-style transcripts.
- **Audiobook shelf** groups local book parts and shows saved progress and estimated remaining time when indexed durations are available. Use **Saved moments** during playback, press `b` at the start, then `B` at the end to save an excerpt.
- Configure per-feed playback speed and skips in `spoken-preferences.json`. **Podcasts** uses the subscription feed URL. **Audiobooks** uses the book folder relative to its configured library root.

```json
{
  "Podcasts":{"https://example.org/feed.xml":{"Speed":1.25,"BackSeconds":15,"ForwardSeconds":45,"IntroSeconds":20,"OutroSeconds":30}},
  "Audiobooks":{"audiobooks/Book title":{"Speed":1.1}}
}
```

Open **Listening reports** for airtime filters such as `type:radio from:2026-12-01 station:wxyz`. Press `x` to write a private CSV or Tab to view discovery and return-listening counts. Open Track Context and press `C` for sourced recording connections. Run `dj dj-note-candidates` to identify recordings that have enough qualified repeat listens to prioritize future stories.

## Catalog, cache, and portable settings

```sh
dj catalog-evidence STATION_ID ANOTHER_STATION_ID
dj directory-coverage genre jazz
dj collection-export "Friday stations" friday.json
dj collection-import friday.json
dj review-media-url "https://example.org/radio.m3u8"
dj cache
dj cache-clear PROVIDER
dj state-export listening-setup.json --podcast-rules
dj state-import listening-setup.json
```

**Catalog maintenance** collects endpoint warnings, duplicate candidates, stale schedules, and external catalog conflicts. Batch evidence review previews proposed station tags and moods. Collection import matches local stations and previews any eligible catalog additions from the file before saving. A media URL review checks HTTP destinations, redirects, and supported nested playlists. For a private playlist under your control, use `--trust-origin http://media.example.test:8080` with the matching origin. This command audits a URL before use.

Set `DJ_MORSECODE_ENRICHMENT_CACHE_MIB` to control the enrichment cache budget per provider. `dj cache` lists cache use, and cleanup asks for confirmation. Portable settings can carry listening profiles and followed radio shows. Use `--podcast-rules` to include download rules for feeds already followed on both devices. Portable settings can reveal your listening preferences.

## Credentials and extra remote libraries

For default providers, set `DJ_MORSECODE_USE_KEYRING=1` and run `dj credential-store jellyfin`, `navidrome`, `lastfm`, or `apple`. macOS uses Keychain. Linux uses `secret-tool` with an available Secret Service. Explicit environment credentials take precedence.

Add up to eight extra Jellyfin or Navidrome accounts in `remote-libraries.json`. Keep each ID stable so saved results can find the original library.

```json
[
  {"ID":"archive","Provider":"jellyfin","URL":"https://media.example.org","Username":"listener"},
  {"ID":"studio","Provider":"navidrome","URL":"https://studio.example.org"}
]
```

Supply credentials through `DJ_MORSECODE_LIBRARY_ARCHIVE_PASSWORD` and `DJ_MORSECODE_LIBRARY_STUDIO_API_KEY`. Browse and search merge results for each provider, and playback routes back to the original library. In **Music Links**, YouTube Music playlist links open in the browser. If a saved track includes playlist context, press `p` to open its playlist or `P` to save the playlist separately.

## Listening workflows

- To restore selected files, run `dj recovery-restore SNAPSHOT shortcuts.json media-queue.json`. Review missing folders and queue references before confirming.
- Open **Rotation preview** for the current station's selection reasons and eligible alternatives. Press `a` to toggle an exclusion or `r` to see session rules.
- Follow a show and refresh **Show calendar**. Run `dj set-stage "Friday drive" 2 show "STATION_ID|Show title"` to use that show in stage 2 if a fresh listing shows it on air when the stage starts. You can choose stage 1, 2, or 3. A matched stage can run until the airing ends. An unavailable or stale airing falls back to programmed radio.
- In **Listening reports**, press Tab for discovery and `t` for the trail from first retained tunes through return visits, qualified tracks, later saves, and collections.
- Open **Media queue** and press `H` to take over playback from another terminal using the same configuration directory. The new terminal resumes from the latest shared checkpoint.
- Run `dj pack-export "Friday drive" friday.json` to export a DJ Set with its referenced station collections and named or smart queues. Run `dj state-import friday.json` on the receiving device to review dependencies and conflicts.
- **Catalog maintenance** lists evidence reviews for older and undated classifications. Review a station's evidence source and date before accepting new classification fields.
- Run `dj dj-note-candidates` to find repeated recordings. Run `dj dj-note-review RECORDING_ID` to enter a short fact and published HTTPS source, preview the pop-up, and confirm that it belongs to the displayed MusicBrainz recording. Now Playing can show up to 10 distinct sourced notes per recognized track when playback lasts long enough, with varied timing. Some recordings have only one sourced fact available.
- In **Offline transcript search**, combine words with `show:NAME` or `speaker:NAME`. Press Enter to play a timed match, `b` to save a moment, or `B` to save an excerpt when its end is known. WebVTT and SRT matches can use the publisher's explicit cue end.
- A narrow Now Playing pane shows the next queue item and the current or upcoming radio show as space and schedule data allow. Use Ctrl+K to reach the queue and show guide.


## Live-radio lyric sync

Radio searches use the artist and track title and check album and duration when those details are available. An exact artist and title can provide plain text when recording versions remain uncertain. User-managed LRC files still take precedence. LRC files can include multiple timestamps per line, millisecond timestamps, and a global offset. [LRCLIB API](https://lrclib.net/docs.txt)

Timing starts from a track change observed on the active stream. The clock freezes on pause and buffering when the player reports its position. It discards synchronization after a position jump. Tuning in mid-song typically shows plain lyrics until a known track boundary. KEXP’s confirmed playlist match can also supply its published album and an approximate mid-song anchor for a calibrated station. Published airtime and local stream audio can differ. KEXP entries marked as live performances use plain lyrics. [KEXP playlist metadata](https://api.kexp.org/v2/plays/)

```sh
dj radio-lyric-offset
dj radio-lyric-offset STATION_ID -4500
dj radio-lyric-offset STATION_ID reset
```

A positive offset shows cues earlier. A negative offset delays them. Use the station ID displayed in the catalog. A calibration of zero explicitly permits publisher timing for that station. Running sessions reload adjustments during playback. Enabling a publisher airtime anchor takes effect on a subsequent track lookup. Settings are stored privately in `radio-lyric-offsets.json`. The redacted diagnostic report includes clock status and the applied offset.

Run `dj catalog-evidence-status` to rank stations with conflicting, stale, or undated evidence. Pass station IDs to inspect each field and source, including current evidence. `dj catalog-evidence` can review refreshed evidence and proposed tags, moods, contexts, or genre changes. Transcript excerpts use explicit cue ends from WebVTT, SRT, Podcast Namespace JSON, supported media-time TTML, and publisher HTML with explicit cue ranges when available. [Podcast Namespace formats](https://github.com/Podcastindex-org/podcast-namespace/blob/main/docs/examples/transcripts/transcripts.md) · [TTML timing](https://www.w3.org/TR/ttml2/#timing-attribute-vocabulary)


## Offline and automation commands

Run `dj help` for the command list.

```sh
dj transcript-list
dj transcript-export EPISODE_ID notes.vtt
dj transcript-refresh EPISODE_ID
dj offline-audit --json
dj recovery-preview SNAPSHOT media-queue.json
dj state-preview friday.json --map libraries.json
dj schedule-audit --json
dj listening-time-export listening.csv type:radio from:2026-12-01
```

Transcript export reads the local cache. Choose `.txt` for readable text, `.json` for the full cached cue records, or `.vtt` for timed captions with speaker labels. WebVTT omits cues for which no end can be determined. Transcript refresh checks the publisher and keeps the existing download and chapters. Offline audit reports files with missing or invalid metadata and partials with a reusable publisher validator. It does not play or delete audio. [WebVTT specification](https://www.w3.org/TR/webvtt1/)

Restore preview shows what resolves locally without applying state changes. DJ Set packs include their named and smart queues, station collections, and the followed shows configured for any stage. The receiving device needs the broadcaster in its catalog and obtains show schedules locally. Imported queue groups receive fresh IDs to preserve album and folder groups within the transferred queue.

Schedule audit reports upcoming local start times, missing targets, invalid rules, and overlapping auto-starts. One terminal can claim each scheduled minute for a shared configuration directory. Listening-time CSV uses the saved journal, writes a private file, and supports `station:`, `type:`, `session:`, `from:`, and `to:` filters.

## Live-radio lyric calibration and local files

First use the station's offset command to enable publisher timing if the station supports it. With DJ MorseCode playing that station, arm calibration in a second terminal and run the mark command as a timed cue begins. Enter the cue's timestamp in milliseconds. The command previews the adjustment and asks you to confirm it for the active endpoint.

```sh
dj radio-lyric-offset STATION_ID 0
dj radio-lyric-calibrate arm STATION_ID
dj radio-lyric-calibrate mark 42300
dj lyric-shift MUSICBRAINZ_RECORDING_ID -750
dj lyric-shift MUSICBRAINZ_RECORDING_ID reset
dj lyric-retry "Artist" "Track"
```

Recording offsets apply when MusicBrainz confirms the recording. A retry clears cached lyric lookup misses for the artist and title. Set `DJ_MORSECODE_LYRIC_FOLDERS` to a path list of private lyric folders. Use `RECORDING_ID.lrc` or an `Artist - Title.lrc` with matching album and duration tags. For local files, an adjacent file with the same stem and the `.lrc` extension is also eligible.

The **More from the Recording** edition in the DJ Notes library groups companion facts and their sources. Playback gives earlier opportunities to facts you have heard less recently.

## Station reliability and programming

```sh
dj publisher-import https://station.example.org/
dj station-provenance STATION_ID
dj station-recordings STATION_ID
dj endpoint-trends STATION_ID
dj set-rehearsal "Friday drive"
dj calendar-export followed.ics
```

Publisher import lists audio links on the station's page and opens the import review for the link you choose. Station provenance shows the local field-change journal. Station recordings summarizes distinct MusicBrainz recordings, artists, and repeat plays over 30 days. Endpoint trends report starts, failures, interruptions, recovery, and startup times in trailing windows. Rehearsal previews stage boundaries and dependencies without playback. Calendar export writes the next seven days of followed airings to a new private file.

Optional configuration files live in the same directory as `radio-lyric-offsets.json`.

| File | Example and effect |
| --- | --- |
| `station-endpoint-recovery.json` | `{"station-id":{"enabled":true}}` allows a proven backup to move first temporarily after repeated primary failures. Explicit stream preferences take precedence. |
| `station-rotation-constraints.json` | `{"enabled":true,"max_consecutive_visits":2,"minimum_related_separation":3}` limits repeat and related station choices when alternatives are eligible. Related stations share a genre or tag. |
| `schedule-exceptions.json` | An `entries` array scopes each entry by `station_url` and local `date` in YYYY-MM-DD format. Use `cancel` or `replace` with a `show_id` or `title`, or `special` with a `replacement` containing `Title`, `Start`, and `End`. Use RFC 3339 timestamps. |

## Offline integrity, library maintenance, and diagnostics

```sh
dj offline-verify
dj offline-jobs
dj offline-resume JOB_ID
dj podcast-episode-speed FEED_URL EPISODE_ID 1.25
dj podcast-episode-speed FEED_URL EPISODE_ID reset
dj moment-collection moments
dj moment-collection save "Road trip" MOMENT_ID MOMENT_ID
dj moment-collection show "Road trip"
dj library-reindex /path/to/music
dj library-reindex /path/to/music --apply
dj queue-snapshots
dj queue-snapshots SNAPSHOT
dj credential-sources
dj playback-incidents
dj listening-context-export context.csv type:radio
```

New podcast downloads record a checksum and size. Offline verification reads those local files and reports older downloads without a recorded checksum. Episode speed takes precedence over the feed speed while retaining its seek and skip settings. Transcript refresh reports moved or removed cues linked to saved moments. Local audiobook files can use a neighboring `book.m4b.chapters.json` with `{"chapters":[{"startTime":0,"title":"Introduction"}]}` when embedded chapters are unavailable. Chapter offsets are in seconds.

Library reindex previews file counts by status and refreshes the selected configured root when you pass `--apply`. Editing a named queue saves its previous contents. Queue snapshot restore previews the replacement and asks you to confirm it. Smart queue rules in `smart-queues.json` can carry `ExcludeArtists` and `ExcludeGenres` as pipe-separated names.

Provider connection reports show the remaining cooldown when one is active. Credential sources show environment presence or keyring lookup configuration without opening the keyring. Set `DJ_MORSECODE_PLAYBACK_INCIDENTS=1` before launching the app to retain the latest session's recent playback events for JSON export. The event records contain phase, timestamp, and elapsed time when available.

An interrupted download remains visible in `dj offline-jobs`. Use its job ID to retry. The download resumes partial bytes when the publisher still returns a compatible validator. Listening context CSV includes recent program titles from the station schedule cache and active DJ Set names where available.

Set `DJ_MORSECODE_RECORDING_COPY_ORDER` to a comma-separated order such as `navidrome:archive,local,jellyfin` to choose the first copy shown in a grouped search result. In Recording Copies, highlight a wrongly grouped alternative and press `d` to record a review for that specific pair.

Set `DJ_MORSECODE_DIRECT_RADIO_RELAY=1` to route direct radio audio through the application's HTTP checks for public destinations and redirects. This mode supports continuous audio streams such as MP3, AAC, and Ogg. Use standard playback for playlist-based streams or local network stations.

To import a local DJ MorseCode listening journal, run `dj history-import listening-history.jsonl 2026-12-01 2026-12-31 station,media,track`. The dates are inclusive. Choose any comma-separated subset of the three event types. Review the count before confirming. Running the same import again skips events already present in the destination.

For a publisher move, run `dj podcast-feed-move OLD_FEED_URL NEW_FEED_URL` and review the replacement feed. Episodes with the same publisher GUID keep their download and playback identity. `dj offline-job-discard JOB_ID` previews removal of a job's partial bytes and asks you to confirm.

When handing a queue to another terminal, the receiving terminal waits for the current owner's final checkpoint. A stale owner's checkpoint can be resumed after its lease expires.

Run `dj remote-library-refresh jellyfin --apply` or `dj remote-library-refresh navidrome LIBRARY_ID --apply` to save a baseline for a configured account. Omit `--apply` to preview changes. The command reads track metadata in pages, up to 50,000 tracks, and compares each scan with the last saved baseline. [Jellyfin item pagination](https://typescript-sdk.jellyfin.org/interfaces/generated-client.LibraryApiGetItemsRequest.html) · [OpenSubsonic catalog pagination](https://opensubsonic.github.io/docs/endpoints/search3/)

Schedule an already cached episode with `dj offline-schedule FEED_URL EPISODE_ID 2026-12-28T06:00:00-05:00`. Run `dj offline-run` from a system scheduler to process up to three due jobs per invocation. Pass a limit from 1 to 10 to change that count. The job file retains its due time across restarts. Failures reschedule from five minutes up to six hours, and `dj offline-resume JOB_ID` can retry sooner.

For Navidrome, add `--skip-unchanged` to reuse a saved baseline when the server reports the same completed scan. Use a full refresh when checking library changes that happened outside the scanner. Jellyfin and servers without a usable scan marker still read catalog pages. [Navidrome scan status](https://www.navidrome.org/docs/developers/subsonic-api/#response-fields)

WebVTT and SRT links published under alternate MIME names are eligible. SRT cue labels such as `Mira: Check the studio clock.` are available to the speaker filter. [Podcast Namespace transcript formats](https://github.com/Podcastindex-org/podcast-namespace/blob/main/docs/examples/transcripts/transcripts.md)

SomaFM playlist timing is available for supported direct channel endpoints. For a calibrated endpoint, the app can use the latest matching playlist timestamp as an approximate anchor. It checks the channel and recording metadata and rejects stale or ambiguous playlist entries. [SomaFM playlists](https://somafm.com/playlist/)

The five 24seven.FM stations expose timestamped now-playing metadata for their documented `/live` endpoints. DJ MorseCode checks the station, active track, and timestamp before using that evidence. Synced lyrics still require recording agreement and a calibrated transport delay. [24seven.FM developer documentation](https://24seven.fm/developers.php)

The **More from the Recording** edition includes companion facts for Semisonic, The Dream Academy, Peggy Lee, Fleetwood Mac, and R.E.M. Each fact keeps its source in the detail view.

Publisher HTML can provide cue starts through duration values on `time` elements, and explicit starts, ends, and speaker labels through cue attributes. [HTML time element](https://html.spec.whatwg.org/multipage/text-level-semantics.html#the-time-element)

## Radio lyric evidence and calibration

```sh
dj radio-lyric-calibrate list STATION_ID
dj radio-lyric-calibrate compare STATION_ID 1 2
dj radio-lyric-calibrate preview STATION_ID 2 -1500
dj radio-lyric-calibrate set STATION_ID 2 -1500
dj radio-lyric-calibrate reset STATION_ID 2
dj lyric-record MUSICBRAINZ_RECORDING_ID LRCLIB_ID
dj lyric-record MUSICBRAINZ_RECORDING_ID reset
dj lyric-coverage STATION_ID
```

The endpoint list numbers the primary and backups in catalog order. Compare previews how the effective correction changes when playback moves between two endpoints. Set and reset require confirmation. Reset restores the station-level correction for that endpoint. Endpoint output shows hostnames and omits full stream addresses.

Use an LRCLIB result ID with a confirmed MusicBrainz recording ID to review a preferred record. Its artist, title, album, and duration still have to pass the available broadcast checks. The radio lookup uses normal matching when it cannot use the reviewed result. Your own LRC files keep precedence.

For a station that publishes AzuraCast metadata, add a private `radio-publisher-sources.json` beside `radio-lyric-offsets.json`. Map the catalog station ID to the station’s public HTTPS now-playing endpoint, for example `{"station-id":"https://radio.example.org/api/nowplaying/main"}`. Verify that the metadata corresponds to the stream you listen to. DJ MorseCode checks the publisher station, title, and freshness before using the match. Enable station or endpoint calibration to use its airtime for approximate lyric timing. [AzuraCast now-playing metadata](https://azuracast.com/docs/developers/now-playing-data/)

Lyric coverage counts timed, plain-text, ambiguous, and missing provider lookup results by station for the last 30 UTC days. It stores daily counts and station IDs. Pausing listening history also pauses collection of new lyric coverage counts.

## Review stations, schedules, and DJ Notes

```sh
dj catalog-evidence --plan evidence.json STATION_ID
dj catalog-evidence-apply evidence.json
dj station-endpoint-risks
dj station-dry-run mellow
dj schedule-rehearsal
dj dj-note-candidates --research
```

A catalog evidence plan is a new private file and can contain station stream URLs. Applying it previews the proposed changes and requires approval against the same catalog baseline. Endpoint risks shows single endpoints, shared hosts, and backups on the primary host. The dry run shows eligible weights, exclusions, and one sample draw. It leaves listening history untouched.

WFMU listings are read in Eastern time, including overnight shows. The seven-day DJ Set rehearsal checks overlapping auto-starts, queue and collection dependencies, and followed-show fallbacks using available cached schedules. [WFMU schedule](https://www.wfmu.org/schedule)

The DJ Notes research view ranks repeated, confirmed recordings by plays relative to their existing cited facts. It also flags duplicate facts and incomplete citation records. **Inside the Arrangement** groups sourced facts for three album recordings, with the same facts eligible for playback pop-ups.

## Review offline and recovery operations

```sh
dj transcript-search 'show:My Show' 'speaker:Guest Name' 'search phrase'
dj transcript-review EPISODE_ID
dj transcript-review EPISODE_ID --apply
dj offline-run --preview 3
dj queue-snapshots --diff SNAPSHOT
dj recovery-rehearse SNAPSHOT
```

Transcript search reads downloaded metadata. Untimed paragraphs still appear in text and JSON and in searches. Seeking, saving timed excerpts, and WebVTT export use timestamped cues. Transcript review fetches publisher transcript metadata and shows added, removed, and shifted cues. Applying the refresh requires confirmation. You can then approve each proposed retime for an identifiable cue bookmark. Removed or ambiguous cues remain available for manual review.

Offline preview shows due jobs, wait times, and jobs that need review. Scheduled downloads use increasing delays for transient failures and honor publisher retry guidance for HTTP 429 and 503 up to 24 hours. Persistent failures and terminal responses require review. Use `offline-resume` for an explicit retry.

A named queue diff shows added, removed, and reordered entries, including repeated copies. The normal restore prompt shows the same diff. A recovery rehearsal restores snapshot files into a temporary directory and verifies the result. It can report unavailable local library references before you attempt a real restore.

## Diagnose and calibrate radio lyrics

The redacted inspector explains whether timed lyrics are waiting for a lookup, recording evidence, a fresh playback sample, or a new timing anchor. It also identifies a playback discontinuity or a publisher-reported live version.

```sh
dj radio-lyric-calibrate arm STATION_ID --multi
dj radio-lyric-calibrate mark 42300
dj radio-lyric-calibrate mark 51200
dj radio-lyric-calibrate mark 61800
dj radio-lyric-calibrate review
dj radio-lyric-calibrate apply
dj lyric-coverage compare 2026-12-01 2026-12-07 2026-12-08 2026-12-14 STATION_ID
```

Mark each timestamp when you hear the corresponding line. Review shows the median and the difference between the highest and lowest corrections. Applying requires confirmation. Switching endpoints discards a multi-mark session. Coverage compares inclusive UTC dates within the retained 30 days and separately counts tracks that reached a timed cue with lyrics visible.

When a compatible broadcaster response supplies a MusicBrainz recording ID, DJ MorseCode checks it against MusicBrainz and the observed track. Live or conflicting versions do not gain timing from this evidence. [MusicBrainz API](https://musicbrainz.org/doc/MusicBrainz_API)

To check your own LRC against a local file, open the existing lyric import preview. Use the arrows to select a cue and adjust timing, Enter to seek, and `s` to save when satisfied.

## Preview programming and station maintenance

```sh
dj station-calendar-import STATION_ID shows.ics
dj followed-show-changes
dj set-simulate "Friday drive" 42 2026-12-31T20:00:00-05:00
dj catalog-evidence-rereview original.json revised.json
dj station-maintenance
```

Import a local calendar with explicit start and end times. The importer supports individual airings, weekly recurrence, exclusions, and dated overrides. Use IANA time zone names for local times. The imported calendar serves that station in the guide. Followed-show changes compare successful weekly publisher snapshots already gathered by the guide and calendar. The seeded set simulation draws through the normal station chooser using current preferences and history. Pass a fixed start to replay the same stage boundaries. A revised evidence plan carries forward fields that still match their reviewed baselines and reports conflicts. Station maintenance puts repeated failures on stations with few endpoint hosts first.

The **Instruments and Overdubs** edition groups sourced facts for R.E.M., The Killers, and Beabadoobee. [R.E.M.](https://songexploder.net/rem) · [The Killers](https://songexploder.net/the-killers) · [Beabadoobee](https://songexploder.net/beabadoobee)

## Review offline listening and recovery

```sh
dj transcript-plan EPISODE_ID transcript-review.json
dj transcript-plan-apply transcript-review.json
dj transcript-collect "Good interview passages" 'speaker:Guest' 'search phrase'
dj offline-pack FEED_URL EPISODE_ID...
dj offline-pack --apply FEED_URL EPISODE_ID...
dj offline-repair DOWNLOAD_ID
dj offline-repair DOWNLOAD_ID verify
dj offline-repair DOWNLOAD_ID metadata
dj offline-repair DOWNLOAD_ID redownload
dj audiobook-replacement list
dj audiobook-replacement OLD_ID NEW_ID --apply
dj queue-snapshot-select SNAPSHOT
dj listening-recap 2026-12-01 2026-12-07 recap.m3u8
dj history-impact 2026-12-01 2026-12-07 track
dj recovery-rehearse SNAPSHOT
```

Transcript plans are private and can include transcript text and bookmark changes. Applying rechecks the cached transcript and recomputes bookmark changes from current records. Transcript collections let you choose passages with usable playback ranges and save them as moments. Untimed matches still identify their episode.

Offline pack sizing uses publisher RSS enclosure lengths. Refresh cached feeds to pick up size data. Unknown sizes are reported for individual review. Repair verifies the existing checksum or offers a reviewed metadata refresh or audio replacement under the existing download ID. Existing marks and download protection continue to use that ID.

Audiobook replacement copies one part’s resume position and moments after comparing durations and adjacent chapter sidecars. Run the command without `--apply` to preview the mapping. Selective queue restore lets you choose numbered changes and review the resulting queue before saving.

Listening recap uses dates in local time and can export available local media into an M3U8 playlist. History impact shows journal and view counts before a deletion, with `--apply` available for a reviewed deletion and reopen verification. Recovery rehearsal opens restored records from temporary files and reports invalid settings and unavailable references.

## Verify radio continuity and review calibration

```sh
dj radio-lyric-calibrate history STATION_ID 1
dj radio-lyric-calibrate undo STATION_ID 1 1
dj radio-publisher-check STATION_ID "Artist" "Track title"
dj lrc-audit /path/to/lyrics
dj lyric-coverage-prune 2026-12-01 2026-12-07 STATION_ID
dj lyric-coverage-prune keep 14 --apply
```

Calibration history numbers the newest change first and records the sample count and spread for reviewed marks. Undo previews the correction in effect and requires confirmation. The inspector reports disagreement when publisher airtime differs from an observed track boundary by more than two seconds. The observed boundary retains priority.

The publisher check requests metadata for the primary endpoint adapter and prints a fixed status without echoing the supplied title or endpoint. LRC audit reports duplicate scopes, invalid offset tags, and times beyond the file's declared duration, with the affected filename and a suggested edit. Lyric coverage pruning previews station-day rows and writes changes only with `--apply` and approval.

## Review station programming

```sh
dj set-compare "Early shift" "Evening set" 42 2026-12-31T20:00:00-05:00
dj station-calendar-import STATION_ID replacement.ics
dj station-calendar-retire STATION_ID
dj station-discovery-digest
dj dj-note-edition-review edition.json
```

The station duplicate review includes grouped history, favorites, followed shows, and endpoint calibration information. Set comparisons use the same seed and start time. Calendar replacement previews changed airings and leaves the current calendar in place if the proposed file cannot be read. The station digest links unfamiliar stations to qualified listens from the last 30 days.

The edition JSON uses a `Name` and a `Recordings` object keyed by confirmed MusicBrainz recording ID. Each value is a list of facts with `Text`, `Source`, and `URL` fields. The command checks duplicate facts and HTTPS citations before saving one reviewed local edition.

## Continue offline listening and check local state

```sh
dj transcript-import EPISODE notes.vtt
dj moment-collection-play NAME
dj offline-pack-pending
dj offline-pack-resume
dj podcast-episode-identities FEED_URL
dj audiobook-rehearse OLD_PART_ID NEW_PART_ID
dj queue-import-review list.m3u8 NAME substitutions.json
dj state-check
```

Transcript import supports local VTT, SRT, plain text, and Changelog-style Markdown. Markdown speaker labels and published time anchors are preserved. [Changelog transcript format](https://github.com/thechangelog/transcripts) Press `v` in the transcript reader to move between available editions. Moment collections play through local files and downloaded episodes. Each finished excerpt advances the saved checkpoint. Use `--restart` to begin again.

An approved offline pack keeps the remaining unscheduled episodes if scheduling is interrupted. Resume checks estimated space again. Episode identity review keeps the original local identity for approved feed changes so existing status and bookmarks still resolve. Audiobook rehearsal compares ordered parts and reports where the book checkpoint, completion markers, and moments would map. Queue import review accepts an optional JSON object mapping original playlist rows to reviewed local replacement paths. Use `--apply` to confirm and save the resulting queue.

Release upgrade rehearsal takes two locally built archives and uses a shared temporary state directory. It launches the old build and checks that the new build can read the seeded queue, progress, preferences, station catalog, endpoint correction, and offline transcript and chapter metadata before exercising synthetic playback.

```sh
python3 -B tools/release/rehearse_upgrade.py previous.tar.gz current.tar.gz
```

## Radio verification and calibration transfer

Set `DJ_MORSECODE_LYRIC_TRACE` to a new file path before starting the app. It records up to 256 events over the first two minutes, including track boundaries, anchor changes, calibration, and cue delay. The trace excludes titles, lyric text, stream URLs, and file paths. A negative cue delay means the next cue's timestamp has not been reached. Run `dj lyric-trace TRACE.jsonl [COMPARISON.jsonl]` to summarize clock sources, track boundaries, recovery events, and cue delays. Passing two traces shows both summaries and the change in mean cue delay.

```sh
dj radio-publisher-check STATION_ID "Artist" "Track" 3m40s
dj station-backup-metadata STATION_ID
dj station-backup-metadata STATION_ID --review ENDPOINT paired-observations.json
dj lrc-repair original.lrc 3 '[offset:0]' repaired.lrc
dj lyric-calibration-export calibration.json
dj lyric-calibration-import calibration.json
```

Publisher checks give a fixed reason when a supported adapter rejects the metadata. The optional duration helps check sources that publish a track length. Backup metadata reports which endpoints can use a publisher timing adapter and shows the latest active review. LRC repair previews one line and the affected cue times, then writes a new file after approval. Calibration transfer uses exact station and endpoint identities and carries eligible history.

To review a backup, enter its endpoint number (2 or higher) and provide 1–20 paired observations. Compare the primary and backup for the same expected track boundary. Each sample needs the observed artist, title, and RFC 3339 boundary timestamp from the last seven days. Include the program when known.

```json
[
  {
    "Primary": {"Artist": "Example Artist", "Title": "Example Track", "Program": "Morning Mix", "Boundary": "2026-12-29T14:04:00Z"},
    "Backup": {"Artist": "Example Artist", "Title": "Example Track", "Program": "Morning Mix", "Boundary": "2026-12-29T14:04:03Z"}
  }
]
```

A track or program mismatch or a boundary difference greater than two seconds switches that backup to plain lyrics for up to 30 days. Approve a fresh review to replace the finding. The app stores comparison counts, the review date, and endpoint identifiers locally.

## Saved stations and programming changes

```sh
dj saved-station-changes --baseline
dj saved-station-changes
dj schedule-once "Friday drive" skip
dj schedule-once "Friday drive" 2027-01-01T22:00:00-05:00 "Late set"
dj station-discovery-digest --save "Stations to try"
dj station-discovery-digest --show "Stations to try"
dj dj-note-edition-history
dj dj-note-edition-history 1 --restore
```

Save a station baseline before a catalog update to compare endpoints, aliases, and schedule sources afterward. One-off schedule changes skip the next recurring occurrence and can put a replacement set into a specified future minute. Saved digest collections retain the reasons behind each selected station. DJ Notes history previews facts and citations before restoring a previous edition.

## Offline editions, queues, and migration

```sh
dj transcript-search "search phrase"
dj transcript-compare EPISODE_ID
dj offline-pack-stage "Weekend trips" FEED_URL EPISODE_ID...
dj offline-packs
dj offline-packs move "Weekend trips" 1
dj offline-packs pause "Weekend trips"
dj offline-packs resume "Weekend trips"
dj offline-packs run "Weekend trips"
dj podcast-episode-aliases FEED_URL
dj podcast-episode-aliases FEED_URL --undo NEW_GUID
dj audiobook-migration-plan OLD_PART_ID NEW_PART_ID migration.json
dj audiobook-migration-apply migration.json
dj queue-repair "Road trip" --apply
dj listening-editions-export editions.json
dj listening-editions-import editions.json
```

Transcript search includes local and cached publisher editions. The comparison shows changed cue times, speakers, and saved moments that may need review. Passage playback checkpoints progress inside the current excerpt and checks the local source and range when resuming.

The pack list counts shared episodes once in its estimated space total. You can pause or reorder staged packs before scheduling. Episode alias undo previews existing listens and marks attached to the old identity. Book migration previews the complete mapping and rechecks the saved plan before copying checkpoints, completion markers, and moments. Queue repair preserves position and repeated entries and keeps a snapshot of the original queue.

A listening edition export contains local transcripts, the reviewed DJ Notes edition, and passage collections with the moments they reference. Keep the bundle private. Restore previews the files and reports library and episode dependencies.

Release CI rehearses an archive upgrade on Linux and macOS, on both Arm and Intel, and retains one report per target. Pull requests also reopen the upgraded fixture with the base-branch binary. The diagnostic redaction check uses synthetic URLs, paths, and provider errors.

## Verify live-radio lyrics

Run the fixture matrix locally. It uses synthetic audio and local metadata responses.

| Scenario | Verification |
| --- | --- |
| Publisher match, alternate recording, and cue timing | `go test ./cmd/dj -run TestRadioLyricReplay -v` reports maximum cue drift, time to first reliable cue, and wrong-version samples. |
| Missing or delayed title metadata and backup recovery | `DJ_TEST_LIVE_MPV=1 go test ./cmd/dj -run TestLiveMPVICYTitleTransitions -v` uses a WAV primary and MP3 backup, different ICY packet intervals, a sustained stall, and a transient older title. |
| Playback continuity and old-cue rejection | `DJ_TEST_LIVE_MPV=1 go test ./cmd/dj -run TestLiveMPVRadioLyricSync -v` checks cue timing across real mpv recovery. `go test ./cmd/dj -run TestStalledRadioCannotCarryCuesAcrossNewAiring -v` checks that an old lyric lookup cannot populate a new airing. |

For an optional listening check, choose a station with publisher timing and one that uses observed track boundaries. Start each with a fresh lyric trace. For each confirmed song, check that the album or version is right, note when the lyrics first synchronize, and look for plain-text fallback when timing or version evidence is uncertain. If the station changes endpoints, check that the new cue follows the current airing. Report timing and clock-source observations without including track titles, URLs, lyric text, or audio.

Run `dj radio-lyric-calibrate drift STATION_ID ENDPOINT` to review up to 30 days of existing endpoint calibration history. The report uses one qualifying multi-mark review per UTC day and requires three days. It suggests a correction only when the reviewed values agree closely and differ materially from the effective correction. Use the existing preview and set commands to review and apply changes separately.

Enable `DJ_MORSECODE_LYRIC_TRIAGE=1` to store recent recurring radio lyric misses locally in the private app configuration. `dj lyric-triage` groups those results by version and reason and links them to the existing retry, alternate-record, and local lyric workflows. The file can contain song titles and album names. Triage respects paused history, keeps up to 256 versions, and prunes observations outside the 30-day window on the next qualifying write.

## Station maintenance and schedule overrides

- Run `dj station-maintenance-audit` manually or from a system scheduler. Each run probes headers for up to 12 due endpoints within 30 seconds, tracks backoff, and reports newly unreachable, recovered, and permanently redirected endpoints. Review any catalog changes separately.
- Run `dj station-discovery-trial STATION_ID tried|keep|dismiss|clear` to record or clear your outcome. The digest skips already reviewed stations, gives similar stations a modest boost when you keep a pick, and stops using dismissed stations as positive evidence. Saved discovery collections show the outcomes alongside the original reasons.
- Run `dj schedule-overrides list` to see upcoming skips and one-time starts. Use `dj schedule-overrides undo skip|once NAME RFC3339` to review and confirm an undo. A skipped original airing and its replacement are independent. Undo the skip to restore the recurring start, and undo the one-time entry to cancel the replacement. Override review checks overlapping DJ Set lengths, including custom stage lengths. If the terminal wakes after a scheduled start or is busy at the scheduled minute, DJ MorseCode reports the missed start and leaves the current playback in place.

## Show agenda and broadcast rundown preview

```bash
dj show-agenda
dj show-agenda 2026-12-28 day youtube
dj agenda-youtube save 'https://www.youtube.com/live/VIDEO_ID' 2026-12-28T19:00:00-05:00 2026-12-28T20:30:00-05:00 'Evening set' 'Host name'
dj agenda-youtube open VIDEO_ID
dj show-agenda-export shows.ics 2026-12-28 week
dj broadcast-rundown rundown.json
dj broadcast-rehearse rundown.json rehearsal.wav
dj broadcast-plan evening 2026-12-28T19:00:00-05:00 rundown.json
```

The agenda reads cached publisher schedules, imported station calendars, manually saved YouTube events, and owned broadcast drafts. Choose a day, week, or month range and optionally filter to radio, YouTube, or broadcast. Use the radio guide or Show calendar to refresh publisher listings. Saving the same YouTube video again asks for approval before moving or renaming the event. Opening a saved event opens the public video in the browser. Use `agenda-youtube remove VIDEO_ID` to review removal. The iCalendar export supports the same date ranges and source filters as the agenda. It includes canonical YouTube links, marks tentative and canceled listings where applicable, and omits producer notes and private media paths.

Press **Ctrl+K** and select **Show calendar** at the top of the command palette. You can also press **i**, then **c**, from Home or Now Playing. Press **d**, **w**, or **m** to switch among day, week, and month. Use **←/→** to change the date and **t** to return to today. **s** cycles sources, **f** filters to followed shows, **/** searches titles and descriptions, **i** filters stations, and **h** filters hosts. Submit a blank filter to clear it. Press **Enter** for details, **p** to tune or open a YouTube video in the browser, and **r** to refresh. Refreshing from a radio event’s details updates its publisher alone.

For automatic updates of saved public YouTube events, set `DJ_MORSECODE_YOUTUBE_API_KEY` using a key from a Google Cloud project with YouTube Data API v3 enabled. The calendar checks nearby saved events about every 30 minutes while open. Run `dj agenda-youtube refresh` to check all saved IDs on demand. The calendar can show a move and report live, ended, or unavailable status. A missing API result is shown as unavailable. The metadata cache expires after 24 hours and manual times remain available. [YouTube Data API](https://developers.google.com/youtube/data/reference/rest/v3/videos/list)

Press **n** in the calendar to create a broadcast draft from a rundown JSON file. Open a broadcast event and press **e** to edit the draft’s time or rundown file, or move an armed occurrence while preserving its prepared audio. **a** arms a future draft and **c** cancels the selected armed occurrence after confirmation. **H** opens local rehearsal and **G** opens the existing live producer controls in the terminal. Live hosting still starts with a muted microphone and requires confirmation at the destination prompt.

A broadcast rundown preview uses declared durations, flags gaps and overruns, and checks for available local media with a broadcast approval flag. Paths are relative to the rundown file. Previewing does not start playback or publish anything. A broadcast plan adds the checked rundown as a draft to the agenda. Saving the same plan name lets you move it after review. Drafts that overlap another broadcast plan are rejected. With ffmpeg installed, `broadcast-rehearse` writes a new private WAV using approved local files. It clips or pads each file to its declared segment duration and represents live slots and unfilled time with silence.

```json
{
  "Name": "Evening show",
  "SlotSeconds": 300,
  "Segments": [
    {"Kind": "station-id", "Title": "Opening ID", "File": "opening.wav", "Seconds": 15, "ApprovedForBroadcast": true},
    {"Kind": "live", "Title": "Host introduction", "Seconds": 285, "Cue": "Open the mic after the station ID"}
  ]
}
```

### Play Schedule and Blind Blocks

Open **Show calendar**, refresh if needed, and press **L** or **P** to review today’s Play Schedule. It includes followed radio airings, the saved-set rules in `dj-schedule.json`, and any configured Blind Blocks. Use **Space** to include other listed radio airings or exclude slots, then **Enter** to start the reviewed lineup. While active, use **L** to review it again, **P** to pause or resume transitions, **S** to skip the current slot, or **X** to stop automation. Playback already in progress can continue after pausing or stopping the schedule. Saved YouTube events remain browser handoffs, and broadcast drafts remain private plans.

To add radio discovery between scheduled airings, put `schedule-blind-blocks.json` in the app configuration directory. Use RFC3339 `Start` and `End` for a dated block, or local `Weekdays`, `From`, and `Until` for a same-day recurring block. Station selection uses the optional `Genre`, `Mood`, `Collection`, `MinEnergy`, and `MaxEnergy` filters. `RepeatWindow` asks the chooser to avoid recent stations where eligible alternatives exist. Set `RotateMinutes` to zero to keep a station until the block is interrupted or ends. Set `MusicPercent` from 0 to 100 to mix in music. With no `MusicLibraries` IDs, music comes from the local index. List configured Jellyfin or Navidrome library IDs explicitly to include their music. Play Schedule loads up to 300 catalog entries per selected remote library and applies genre and repeat limits to eligible tracks. Mood and energy apply to radio picks. A completed track triggers another pick within the active block. Scheduled stations or sets take precedence whenever they are due.

```json
[
  {"Weekdays": ["mon", "tue", "wed", "thu", "fri"], "From": "09:00", "Until": "17:00", "Genre": "Jazz", "RotateMinutes": 20, "RepeatWindow": 4}
]
```

Run `dj dj-note-popup-preview RECORDING_ID LENGTH_SECONDS [SEED]` to preview pacing and the ten-popup limit using locally available reviewed, personal, and curated notes. The preview consults recency and flags repeated or long facts without updating playback history.

Run `dj dj-note-citation-audit RECORDING_ID` to check the reachability of citations for a recording. The report checks HTTPS response headers, flags missing and redirected sources for review, and never edits a citation or uses its query string. Reachability alone does not verify the claim.

### Review a lineup or recover it after restart

Press **L** in the followed-show calendar to preview today's listening lineup. Use **Space** to include or exclude a slot and **Enter** to start the reviewed selection. The calendar shows the next planned switch. Press **P** to start directly or to pause the current schedule.

Optional settings live in `play-schedule.json` beside `schedule-blind-blocks.json`. Set `Overlap` to `earliest` to keep the earlier scheduled airing during an overlap or `latest` to give the newer start priority. Set `Unavailable` to `continue` to skip an unreachable scheduled station and consider another slot or a Blind Block. The default `wait` leaves the slot in place until the next scheduled change. Set `OfferResume` to `true` to retain the day's selections. After restart, refresh the calendar and press **R** to review the still-matching slots. While Play Schedule is active, fresh publisher data can move or cancel selected radio shows. The calendar reports the update and the next handoff. Cached or ambiguous listings leave the selections in place. A restart still requires explicit review, and moved or expired events are excluded from that checkpoint review. Neither launching DJ MorseCode nor opening the calendar starts that saved lineup.

A radio interlude now survives a restart. Continue the media queue to finish the interlude. When the queue ends, **Resume radio** offers the saved station, intent, or DJ Set from Home. If a show was identified at the interruption, the app checks available schedule data and reports whether it is still on air, moved, canceled, ended, or unverified.

### Send a prerecorded rundown to an Icecast source mount

Put the complete source mount URL and optional source username in a local JSON file such as `destination.json`. If the username is omitted, it defaults to `source`.

```json
{"URL": "https://radio.example.org/evening.ogg", "Username": "source"}
```

Use `dj broadcast-destination DESTINATION.json` to preview the configuration. To send a fully prerecorded rundown, provide the source password through `DJ_MORSECODE_BROADCAST_PASSWORD` or the optional OS credential store and run `dj broadcast-send DESTINATION.json RUNDOWN.json`. Review the destination prompt before continuing. The command renders approved local sources with FFmpeg and sends an Ogg Opus stream to the configured mount. HTTPS is required outside loopback. The password is passed in the source request only. Use Ctrl+C to stop the send. [Icecast setup](https://www.icecast.org/docs/icecast-trunk/basic_setup/) · [FFmpeg Icecast protocol](https://ffmpeg.org/ffmpeg-protocols.html#Icecast)

### Run unattended broadcasts

Create a future draft with `broadcast-plan`, then arm it with a destination. Arming shows the rundown and planned airtimes, asks for confirmation, and pre-renders a private Ogg Opus file. The scheduler sends the prepared file. Later changes to the rundown or destination JSON require a new airing approval.

```bash
dj broadcast-arm evening destination.json
dj broadcast-arm weekly-show destination.json --weekly America/New_York 12
dj broadcast-schedule
dj broadcast-schedule cancel weekly-show
dj broadcast-run --watch
```

Use a distinct draft for each scheduled series. Weekly scheduling preserves the draft's local wall-clock time in the named zone and skips nonexistent local times during a daylight-saving transition. Overlapping armed shows are refused. The schedule and agenda report sending, completed, missed, failed, canceled, and interrupted airings.

Run `broadcast-run --watch` under a background service or process supervisor with `DJ_MORSECODE_BROADCAST_PASSWORD` configured. The runner checks once a second and does not need the terminal interface. `broadcast-run` without `--watch` checks once. A start more than 30 seconds late is marked missed. A start inside that window can finish late. The runner records its claim before sending. If the process stops unexpectedly, the next runner marks that airing interrupted and leaves it for review.

### Host a live show

Use the same destination file and password with `dj broadcast-live DESTINATION.json MICROPHONE`. On macOS pass an AVFoundation audio device name or index. On Linux pass a PulseAudio-compatible input name such as `default`. FFmpeg needs the corresponding input driver and the libopus encoder.

After confirming the mount, the source connects with the microphone muted. When the server accepts the source, enter `unmute` to speak, `mute` to go quiet, `gain 0–200` to set gain as a percentage, or `status` to see the mic state, elapsed time, and latest PCM peak. Enter `stop` or press Ctrl+C to disconnect. The status reports when the source server accepts the connection. It does not independently monitor listener audio.

#### Privately cue a rundown and duck music

Pass a local rundown and name the private headphones output by its mpv device ID. List device IDs with `mpv --audio-device=help`. You can bring approved local audio on air without configuring a private monitor. Use headphones for cue audio so the microphone does not pick it up.

```bash
dj broadcast-live DESTINATION.json MICROPHONE --rundown RUNDOWN.json --cue-device MPV_DEVICE
```

| Command | Action |
| --- | --- |
| `rundown` | List segment numbers and types. |
| `cue N` | Preview the segment from its start through the private device. |
| `cue-stop` | Stop the private preview and clear the cue. |
| `take [N]` | Play an approved local segment from its start in the broadcast mix. Omit the number to use the cued segment. |
| `bed-stop` | Stop program music. |
| `music 0–100` | Set the program music level. The default is 70%. |
| `duck 0–100` | Set the percentage of the program music level retained during speech. The default is 25%. Set 100 to disable ducking. |
| `status` | Check mic state, program audio, and the latest audio peaks. |

Private playback uses a separate monitor process. It never enters the program mix unless you explicitly take a segment. The music level drops when the unmuted mic detects speech, stays down across brief gaps, and rises gradually after you stop speaking. Ending a private cue does not control the audio on air.

#### Build a template and rehearse a hybrid show

```bash
dj broadcast-template rundown.json template.json --measure 2 1 3
dj broadcast-rehearse-live rehearsal.wav --rundown template.json
dj broadcast-rehearse-live rehearsal.wav --rundown template.json --mic-check MICROPHONE
```

The template command previews a new copy. Pass each segment number once to reorder the rundown. With `--measure`, FFprobe measures durations for approved local audio. Review any gaps or overruns before saving. The destination must be a new file.

Interactive rehearsal runs locally and produces a WAV and event log. Add `--cue-device MPV_DEVICE` to test the private monitor. The optional `--mic-check` captures a two-second input sample, reports peak and clipping, and discards the sample. Rehearsal uses a silent microphone so you can practice handoffs without recording your voice. The recording summary includes total silence and clipped samples in the program mix.

The same rundown controls are available during a live broadcast. After the source confirms the connection, run `fallback N` to select approved local backup audio, then `auto` to start the rundown clock.

| Command | Action |
| --- | --- |
| `auto` | Start the timed rundown at its first segment. |
| `fallback N` | Select approved rundown audio for a missed mic handoff or an unavailable segment. |
| `next` | Show the next cue and its countdown. |
| `host` | Take the microphone during the active live slot. |
| `return` | Mute the microphone and return to fallback for the rest of the slot. |

Each new slot starts muted. If nobody takes a live slot, automation uses the fallback when configured and otherwise sends silence. The next slot starts at its planned offset even if a mic break ends early. The rundown ends with the microphone muted. Use `stop` to end the source connection.

#### Recover a connection and keep a private airing

With an accepted source, a failed output write or ten seconds without encoded output can trigger up to two reconnect attempts. The rundown clock continues. A reconnect starts with the mic muted, skips interrupted audio, and uses any configured fallback until the next cue. Take the mic again explicitly if the live slot is still open. Use `stop` or Ctrl+C to end the session.

```bash
dj broadcast-live DESTINATION.json MICROPHONE --rundown template.json --record airing.wav
```

Recording is optional. It writes the outgoing program mix to a new private WAV and records source acceptance, interruptions, rundown cues, microphone state changes, actual program audio starts, and operator requests in `airing.wav.events.jsonl`. The log uses elapsed milliseconds so you can see breaks in transmission where the WAV contains only captured PCM. It does not verify what listeners heard.

## Search, reminders, and calendar export

```bash
dj show-agenda --search 'jazz Friday'
dj show-agenda 2027-01-08 day radio --search 'morning 09:00'
dj show-agenda-export selected.ics 2027-01-08 week --series 'STATION_ID/SHOW_ID'
dj agenda-override move AIRING_ID 2027-01-08T10:00:00-05:00 2027-01-08T11:00:00-05:00
dj agenda-override cancel AIRING_ID
dj agenda-override clear AIRING_ID
dj agenda-alerts set 'STATION_ID/SHOW_ID' 30
dj agenda-alerts
```

The agenda prints airing and series IDs. When an entry has a single ID, use it for either purpose. Search matches all words across labels, available descriptions, source names, and local day and time. The agenda uses saved and cached listings and shows when a station schedule is unavailable. Refresh a publisher through the show guide or followed-show calendar. Calendar export can select a series and includes public links for saved YouTube events and matching built-in station homepages.

An imported event keeps its identity through iCalendar UID and recurrence ID. Publisher entries without occurrence IDs keep their identity across unambiguous same-day changes in the publisher time zone. A saved YouTube event uses its video ID. Personal overrides change your agenda and followed radio lineup without editing the original source. A manually saved YouTube event can also be moved by saving the same link with new times.

Use `agenda-alerts` interactively or run it periodically from your system scheduler to receive upcoming, moved, or canceled notices for subscribed series. It respects quiet hours in `show-reminders.json`, remembers reminders across invocations, and reports overlaps with your own broadcasts. Set the lead time to zero to remove a series. Alerts reflect the current local listings. A missing or unavailable schedule entry does not count as a cancellation.

## Review a broadcast or DJ Set

```bash
dj broadcast-review rehearsal.wav rundown.json
dj broadcast-review airing.wav --clip 30s 2m15s excerpt.wav
dj set-comparison 'Friday Drive'
```

The rehearsal scorecard compares the recorded cues and durations with the source rundown. It reports digital silence in prerecorded segments when the event log has PCM offsets. Review a clip's offsets and duration before confirming export to a new private WAV. Offsets refer to the recorded audio timeline. The event log records elapsed wall time separately, including interruptions.

Set comparison uses the latest saved run with the requested name. New recaps include planned stages, radio visits, queue starts, and recorded fallbacks. Older recaps remain available in the original recap view.

For broadcast recovery, add `"Recovery": "stop"`, `"Recovery": "skip"`, or `"Recovery": "fallback"` to a segment. For fallback, set `"RecoveryFallback"` to the one-based index of approved local audio in the rundown. Live recovery keeps the microphone muted and advances on the existing rundown clock. To use a recovery policy in unattended mode, re-arm the draft so the scheduler can retain the approved segment boundaries. It uses only the prepared archive and attempts recovery at most twice. Recovery can take time to prepare on longer shows.

## Recover an offline episode or select an audio output

```bash
dj offline-audit
dj offline-recover DOWNLOAD_ID
dj offline-recover DOWNLOAD_ID --apply EXPECTED_SHA256
dj audio-output
dj audio-output set DEVICE
dj audio-output reset
```

Offline recovery previews on-disk audio and the locally known episode identity. Use a trusted checksum for the exact enclosure to confirm a relink or promote a complete file left as a partial. Recovering an episode keeps its bookmarks and protection marker. Resume an incomplete download through the offline job commands.

Audio output selection takes effect on the next launch. DJ MorseCode uses the system default if the saved device is missing at launch or disappears from mpv's available device list during playback. The preference is retained for the next launch.

## Review station sources and listening recovery

Assisted Station Import and classification refresh show the source, observation date, and reason for catalog suggestions. Publisher descriptions and schedules can support classification. Recent qualified recording matches appear as supporting context in refresh and batch evidence reviews.

In the station editor, press `r` to refresh classification. Review language and region as separate fields with **Space**. Language can come from the publisher page’s declared language. A country code can come from the station address in the publisher’s structured metadata. Press **Enter** to review the accepted changes before saving.

Use `dj catalog-conflicts STATION_ID SOURCES.json` to compare two or more directory or publisher candidates against an existing station. In the JSON array, provide `Source` and `ObservedOn` in YYYY-MM-DD format, plus the available `Name`, `Genre`, `Tags`, `Moods`, `Contexts`, or `StreamURL` values. Choose a source for each changed field or press Enter to keep your current value. The command previews all changes, asks for final confirmation, and checks that the catalog still matches the reviewed version. When you change the primary stream, the previous stream becomes a backup.

```bash
dj transcript-cache FEED_URL
dj transcript-cache FEED_URL EPISODE_ID
dj transcript-edition FEED_URL EPISODE_ID
dj transcript-edition FEED_URL EPISODE_ID -12
dj transcript-search 'show:My Show' 'interview phrase'
```

Open or refresh the podcast feed first. The transcript cache fetches up to ten selected transcripts per invocation and stores up to 100 episodes separately from audio. Cached transcripts are available for CLI search and playback. If the enclosure changes or published cue times exceed the episode duration, DJ MorseCode can display the text without timed cues. Verify an offset yourself before entering it. Each offset applies only to the reviewed audio and transcript combination. Dynamic ad changes can still affect timing when publisher metadata stays the same.

When timing changes at several points in the same episode, supply an initial offset in seconds followed by reviewed segment starts and offsets in Go duration syntax. For example, `dj transcript-edition FEED_URL EPISODE_ID 0 15m=+4.5s 35m=-2s` leaves the opening in place, adds 4.5 seconds from the original 15-minute point, and subtracts two seconds from the original 35-minute point. Choose boundaries between cues and confirm the preview against the audio. A changed transcript or enclosure requires a new review. Podlove publisher HTML can retain speaker names and visible cue times, with a readable fallback when the page publishes text alone.

```bash
dj offline-show-limit FEED_URL 512
dj offline-packs preview 'Morning shows'
dj offline-packs run-next
dj queue-revisions 'Friday mix'
dj queue-revisions 'Friday mix' SNAPSHOT.json current
dj queue-snapshot-select SNAPSHOT.json
```

Offline show limits are in MiB. Set zero to use the global limit alone. Pack previews count partial files, protected episodes, and scheduled reservations. Use `offline-packs move` to set pack priority. `run-next` schedules the first active pack in that order. The downloader rechecks the show limit before installing audio.

The library watcher uses unique matches by filename, size, and modification time to suggest moves. Open **Batch file relink** to see affected queues, Saved Tracks, resume positions, or moments before approving replacements. Named queue revision comparison reads the versions on disk. In selective restore, enter change numbers or `group:NAME` as shown in the preview. The reviewed queue must still match when you save.

Eligible remote finite media gets one retry after a recognized transient failure or startup timeout. A saved alternate you choose can carry a checkpoint when the recording ID or ISRC matches and the advertised durations differ by at most two seconds.

## Sharing reports and exports

Set `DJ_MORSECODE_PLAYBACK_INCIDENTS=1` to keep a bounded local capture for `dj playback-incidents`. The export uses relative time and fixed event and source categories, including queue skips, storage failures, and provider check activity. The private capture on disk includes absolute event times.

| Output | What it contains |
| --- | --- |
| Copyable diagnostics, playback incident export, radio lyric trace | Playback state and timing, event categories, and counts. |
| Catalog provenance and maintenance output | Station identifiers, source descriptions, and endpoint hosts or paths depending on the command. Provenance strips user info, URL queries, and fragments. |
| Listening and history CSV, backup and migration bundles | Listening timestamps, preferences, and potentially private paths or source URLs. |
| Playlist exports, transcript editions, broadcast recordings and clip exports | File references, publisher text, or recorded audio. |
| Agenda iCalendar | Scheduled show titles and times, with supported public links. |
| Reversible migration receipt | Private copies of the destination files changed by the reviewed migration. |

Review explicit exports before sharing them outside your own devices.

## CLI scheduling, broadcasting, and library tools

For a station that publishes a direct iCalendar feed, set its schedule URL to the feed URL and run `agenda-radio refresh`. The CLI uses explicit publisher occurrence identifiers to preserve moves, including across calendar days. Unambiguous same-day matching is available for publisher rows with series identity alone.

Find **The Current** in the built-in station catalog. Its schedule provides dated show and host metadata for published current and past airings. Its direct MP3 and AAC endpoints also support publisher playlist timing when the track identity matches and the endpoint is calibrated. [The Current schedule](https://www.thecurrent.org/schedule/the-current)

WWOZ's dated schedule uses Central time and the current published week. The adapter rejects an out-of-date week when refreshing. KEXP, KUTX, and WFMU expose presenter information where their listings separate it from the show title. [WWOZ schedule](https://www.wwoz.org/schedule)

Run `python3 -B tools/check_performance.py` to check playback sampling, large history projection, library search, enrichment cache churn, and fixture-backed lyric lookup latency and allocations. The in-memory enrichment cache holds up to 512 track matches.

For a local release check, pass `--rollback` to `tools/release/rehearse_upgrade.py` with archives for your platform. The older build reopens the catalog, calibration, and offline metadata using `state-check`, `radio-lyric-calibrate`, and `offline-audit`. Use a baseline archive that has these commands.

| Command | Use |
| --- | --- |
| `dj agenda-radio refresh STATION_ID` | Refresh one publisher schedule or report a cached fallback. |
| `dj agenda-radio details STATION_ID` | See program descriptions, followed status, and any supplied presenter, language, or topic. Imported iCalendar can supply these with `X-PRESENTER`, `X-LANGUAGE`, and `CATEGORIES`. |
| `dj agenda-next` | Check what is on now and what starts next. Saved YouTube events offer the explicit browser handoff command. |
| `dj blind-blocks` | List configured blocks. Use `preview` for today's windows, `add FILE.json` for a reviewed addition, and `remove NUMBER` for a reviewed removal. The JSON uses the same block fields as `schedule-blind-blocks.json`. |
| `dj library-editions local QUERY` | Find editions by artist or album and list all their tracks. Use `jellyfin` or `navidrome` for a configured default server, add `--library ID` to select a named server, or use `all` to compare local and configured remote libraries. Remote scans read up to 200,000 tracks per library within a two-minute command budget. The combined view accepts up to 200,000 tracks with album metadata and keeps different provider album IDs separate. |
| `dj music-handoff preview URL` | See the canonical browser destination and existing saved link. Use `save` to review a new link or a changed playlist context, `import FILE` to review a batch, or `open` to confirm opening it. Use `group NAME ORDERED_LINKS.txt` to review and save a collection in playlist order. |
| `dj recording-connections MUSICBRAINZ_ID` | View sourced relationships and indexed local copies. Add `--remote` to check configured Jellyfin and Navidrome libraries for exact recording IDs. Use `--open NUMBER` for a reviewed browser handoff. |

For an existing remote catalog, an interrupted refresh can resume from saved pages when the server reports the same completed scan revision. A changed revision or comparison baseline invalidates those pages. The comparison baseline advances only after a complete successful refresh with `--apply`. Servers without a completed revision start a fresh scan.

To group local audiobook files explicitly, place `audiobook.parts.json` in their folder. Use `{"Parts":["01.mp3","02.flac"]}` with each regular sibling audio file listed once in playback order. Existing folder-based M4B grouping remains available outside explicit groups.

Use `dj broadcast-preflight DESTINATION.json` to test the local Ogg Opus encoder. Add `--connect` for a connection to the configured host, including TLS negotiation for HTTPS. Source authentication is checked when you go on air. To store the source credential, run `dj credential-store broadcast` and enable `DJ_MORSECODE_USE_KEYRING=1`. The environment password takes precedence. Use `dj credential-remove PROVIDER` to remove the corresponding stored value.

Approved rundown audio must resolve inside the rundown directory. Live and rehearsal commands accept `duck-config PEAK ATTACK_MS HOLD_MS RELEASE_MS` to adjust ducking for the current run. Enter `duck-config` by itself to see the settings, and `rundown` to see timing and the active slot. Outside timed automation, `crossfade NUMBER MILLISECONDS` mixes the current bed into the next approved segment over 20–2,000 ms. `dj broadcast-listing PUBLIC_LISTEN_URL` produces JSON for upcoming and canceled broadcasts. Pass only a public listener URL you intend to publish. The listing contains titles and times, plus public status and the supplied link.

Set `PublicTitle` in the rundown to include a reviewed title in the Ogg Opus stream headers. The title is shown at live connect or prerecorded approval and carried into scheduled recovery. Producer notes and other input file tags are excluded. This sets the title at stream start. [Icecast metadata support depends on the source format](https://github.com/xiph/Icecast-Server/blob/master/admin/updatemetadata.xsl).

## Audiobook positions and transcript timing

```bash
dj audiobook-navigate PART_ID position 1h12m --apply
dj audiobook-navigate PART_ID chapter 6
dj audiobook-passage save 'Favorite passage' PART_ID 45m 52m
dj audiobook-passage play 'Favorite passage'
dj transcript-drift FEED_URL EPISODE_ID
```

Whole-book positions use indexed part durations. Chapter navigation uses local chapter sidecars. Include `--apply` to review saving a position for the next book resume. Saved passages can cross parts. Playback keeps a separate checkpoint, so rerunning the command continues the passage. Use `--restart` to start it from its beginning.

Transcript drift compares a cached timed transcript against the same publisher format for the same enclosure. It reports a sustained change in offsets when enough unique cues match. The report leaves the cache and timing alignment in place.

Station import can review classifier language and country suggestions when supported by the publisher page's language or the directory country code. Use `x` in the CLI review to clear both suggestions before saving.

## Migration and retention previews

```bash
dj migration-manifest export private-bundle
dj migration-manifest preview private-bundle
dj migration-manifest apply private-bundle
dj migration-manifest resume private-bundle
dj migration-manifest apply-reversible private-bundle
dj migration-manifest rollback private-bundle
dj offline-migration export private-audio DOWNLOAD_ID
dj offline-migration preview private-audio
dj offline-migration import private-audio
dj history-retention-preview 365 365 180
dj listening-drilldown 2026-12-01 2026-12-31 station:STATION_ID
```

The migration manifest records verified fingerprints for catalog, state, calibration, listening editions and subscriptions. Preview verifies the bundle and checks the destination using the existing import reviews. Use `apply` to review and confirm each component in order. Decline a component to pause. Use `resume` with the same bundle and destination to skip completed components and review the pending one again. An interrupted component may already have made some changes. Keep the bundle and the destination's migration receipts private.

Use `apply-reversible` to stage the catalog, portable listening state, calibration, listening editions, and podcast subscriptions in a temporary profile. It supports up to 1,000 destination files and 32 MiB of state per snapshot. Use `rollback` with the same bundle to review the recorded changes. Rollback refuses files edited since the migration and removes only saved-track rows created by that import. Close other DJ MorseCode sessions and stop queue playback before applying or rolling back. Keep the destination receipt private.

Keep the saved-track import ID printed by a confirmed `state-import` or regular migration. Run `dj state-undo-saved-tracks IMPORT_ID` to review and undo the saved-track rows added by that import. Earlier saved tracks, later edits, playback history, and other imported settings stay in place.

Offline migration carries selected completed episodes, their metadata and protection flags. Preview checks the audio against the manifest and reports space needed. Import checks the destination budget and available disk space, asks for confirmation, and keeps existing downloads. Progress and bookmarks travel with the state and listening editions exports.

The retention preview shows journal and derived-view counts before and after the proposed limits. The drilldown groups activity by station and recording or media item. It can filter by station, source or session and reports indexed local copies when recording IDs match. Its publisher schedule rows count matching radio observations only when an explicitly dated station schedule was checked at or after the airing ended. Refresh supported publisher schedules to build a private archive of dated evidence. The archive retains up to 90 days and 2,048 occurrences per publisher schedule cache. Ambiguous, cancelled, or rescheduled occurrences can be omitted. The count includes confirmed tunes and qualified track listens.

## ASCII video preview

Run `dj ascii-video --demo` to see an original nighttime radio station scene with layered terrain, moving fog, and rain. The demo renders up to 240 columns at a target of 18 frames per second. Local video can render up to 360 columns, depending on the source aspect ratio and terminal size. It ranks glyphs by measured ink coverage, uses the source color in each cell, and preserves prominent edges with directional glyphs. The measured-density approach was inspired by [ASCII-generator](https://github.com/vietnh1009/ASCII-generator). Run `dj ascii-video FILE` with FFmpeg installed to render a local video. Playback is silent and fits the terminal as it resizes. On terminals with 256-color or true-color support, playback starts in colored ASCII glyph mode. Press **b** to switch to and from Unicode blocks, which can show two colors across four quadrants in each cell. Press **c** for monochrome ASCII and back. Other terminals use monochrome ASCII. Local files retain their source aspect ratio, including portrait clips. Press **Space** or **p** to pause or resume, and **q** or **Esc** to quit.

Pass a local folder to play its supported videos and GIFs in filename order. Use **n** or **Right** for the next animation, **Left** for the previous one, and **l** to toggle looping. A single file restarts when loop is on. A collection wraps to its first file. The built-in demo loops continuously.

```bash
dj ascii-video --loop path/to/animation.mov
dj ascii-video --loop path/to/animations
DJ_MORSECODE_ANIMATIONS_DIR="$HOME/Videos/Animations" dj
```

While listening, press **e** for Enhancements, then **v** to turn on the ASCII visualizer. Press **e**, then **v** again to turn it off, or press **Esc** from the visualizer to return to playback. You can also open **ASCII visualizer** from **Ctrl+K**. The built-in scene plays when no animation folder is configured. With a local collection, each visual loops by default until the next detected song. Press **s** to switch between song-driven and end-of-animation cycling. Standalone ASCII playback stays silent.

Run `dj ascii-video --open YOUTUBE_URL` to open a YouTube video in the browser. Rendering YouTube frames in the terminal remains pending an authorized frame-access path. [YouTube IFrame Player API](https://developers.google.com/youtube/iframe_api_reference) · [YouTube developer policies](https://developers.google.com/youtube/terms/developer-policies)
