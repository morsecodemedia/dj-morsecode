package main

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
	"github.com/morsecodemedia/dj-morsecode/internal/youtube"
)

type portablePosition struct {
	Item     source.MediaItem
	Position time.Duration
}

type portableState struct {
	SmartRules         []smartQueueRule      `json:",omitempty"`
	ListeningProfiles  []listeningProfile    `json:",omitempty"`
	FollowedShows      []followedRadioShow   `json:",omitempty"`
	PodcastRules       []podcastSubscription `json:",omitempty"`
	StationCollections []stationCollection   `json:",omitempty"`
	MusicGroups        []musicLinkGroup      `json:",omitempty"`
	SetRecaps          []setRecap            `json:",omitempty"`
	NamedQueues        []namedQueue          `json:",omitempty"`
	Moments            []mediaBookmark       `json:",omitempty"`
	PersonalNotes      []portableNote        `json:",omitempty"`
	Version            int
	Favorites, Pinned  []string
	Saved              []observation.SavedTrack
	Upcoming           []source.MediaItem
	Positions          []portablePosition
	MusicLinks         []musicLink  `json:",omitempty"`
	HiddenStations     []string     `json:",omitempty"`
	ReducedStations    []string     `json:",omitempty"`
	DJSets             []savedDJSet `json:",omitempty"`
}

func stateFile(path string) (*os.File, error) {
	// A portable export may contain listening activity and must be kept private.
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
}

func exportState(path string, podcastRules ...bool) error {
	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		return err
	}
	pinned, err := radio.OpenUserPinnedIntents()
	if err != nil {
		return err
	}
	sink := observation.OpenUserListeningSink()
	if sink.Err() != nil {
		return sink.Err()
	}
	_, queue, err := openQueueState()
	if err != nil {
		return err
	}
	_, positions, err := openMediaProgress()
	if err != nil {
		return err
	}
	state := portableState{Version: 1, Favorites: favorites.IDs(), Pinned: pinned.IDs()}
	dir, err := musicLinksDir()
	if err != nil {
		return err
	}
	state.MusicLinks, err = readMusicLinks(dir)
	if err != nil {
		return err
	}
	if err := exportListeningPreferences(&state); err != nil {
		return err
	}
	if err := exportCollections(&state, model{ObservationHistory: sink}); err != nil {
		return err
	}
	if err := exportRecentCollections(&state); err != nil {
		return err
	}
	slices.Sort(state.Favorites)
	slices.Sort(state.Pinned)
	seen := make(map[string]bool)
	addPosition := func(item source.MediaItem) {
		if !item.Valid() {
			return
		}
		key := progressKey(item)
		if pos := positions[key]; pos > 0 && !seen[key] {
			if portable := portableItem(item); portable.Valid() {
				state.Positions = append(state.Positions, portablePosition{Item: portable, Position: pos})
				seen[key] = true
			}
		}
	}
	for _, track := range sink.SavedTracks() {
		addPosition(track.Media)
		track.Media = portableItem(track.Media)
		track.Alternates = portableSavedCopies(track.Alternates, portableItem)
		if !track.Media.Valid() && len(track.Alternates) > 0 {
			track.Media, track.Alternates = track.Alternates[0], track.Alternates[1:]
		}
		state.Saved = append(state.Saved, track)
	}
	for _, item := range queue.Upcoming {
		addPosition(item)
	}
	state.Upcoming = exportPortableQueue(queue.Upcoming)
	_, media, _ := sink.ListeningObservations()
	for _, event := range media {
		addPosition(event.Item)
	}
	if err := exportPortablePreferences(&state, len(podcastRules) > 0 && podcastRules[0]); err != nil {
		return err
	}
	file, err := stateFile(path)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(state)
	return finishStateExport(file, err)
}

func finishStateExport(file *os.File, err error) error {
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return err
}

func portableItem(item source.MediaItem) source.MediaItem {
	item.QueueGroup = ""
	if !item.Valid() {
		return source.MediaItem{}
	}
	switch item.Ref.Source.Kind {
	case source.KindLocal:
		if item.Ref.ID == "" || !filepath.IsLocal(filepath.FromSlash(item.Ref.ID)) {
			return source.MediaItem{}
		}
		item.Ref.Source.URI, item.Ref.URI = "", ""
		item.TranscriptURL, item.TranscriptType, item.ChaptersURL = "", "", ""
		clear(item.TranscriptAlternates[:])
	case source.KindNavidrome, source.KindJellyfin, source.KindPodcast, source.KindYouTube:
		if item.Ref.Source.Kind == source.KindYouTube {
			if reference, ok := youtube.ParseURL(item.Ref.URI); !ok || reference.Kind != youtube.ReferenceVideo {
				return source.MediaItem{}
			}
		}
		for _, address := range []*string{&item.Ref.URI, &item.Ref.Source.URI, &item.TranscriptURL, &item.ChaptersURL} {
			if *address == "" {
				continue
			}
			parsed, err := remote.URL(*address, nil)
			if err != nil {
				return source.MediaItem{}
			}
			if parsed.RawQuery != "" && !portableYouTubeQuery(parsed) {
				return source.MediaItem{}
			}
			*address = parsed.String()
		}
		if item.Ref.Source.Kind != source.KindPodcast {
			clear(item.TranscriptAlternates[:])
		}
		if item.Ref.Source.Kind == source.KindPodcast {
			var alternates [source.MaxTranscriptAlternates]source.TranscriptLink
			next := 0
			for _, link := range item.TranscriptAlternates {
				if address, err := remote.URL(link.URL, nil); err == nil && address.RawQuery == "" {
					link.URL = address.String()
					alternates[next] = link
					next++
				}
			}
			item.TranscriptAlternates = alternates
			if guid, err := url.Parse(item.Ref.ID); err == nil && guid.IsAbs() && (guid.User != nil || guid.RawQuery != "") {
				return source.MediaItem{}
			}
		}
	default:
		return source.MediaItem{}
	}
	return item
}

func portableYouTubeQuery(address *url.URL) bool {
	if address.Hostname() != "www.youtube.com" && address.Hostname() != "youtube.com" {
		return false
	}
	params := address.Query()
	return address.Path == "/watch" && len(params) == 1 && len(params["v"]) == 1 && agendaVideoID.MatchString(params.Get("v"))
}

func restorePortableItem(item source.MediaItem, root string) source.MediaItem {
	return restoreMappedPortableItem(item, root, nil)
}

func restoreMappedPortableItem(item source.MediaItem, root string, mapping map[string]string) source.MediaItem {
	if item.Ref.Source.Kind == source.KindLocal {
		if id, ok := mapping[item.Ref.Source.ID]; ok {
			item.Ref.Source.ID = id
		}
	}
	item = portableItem(item)
	if item.Ref.Source.Kind == source.KindLocal {
		if id := item.Ref.Source.ID; id != "" {
			roots, _ := configuredLocalLibraries()
			dir := roots[id]
			if dir == "" {
				return source.MediaItem{}
			}
			absolute, err := filepath.Abs(dir)
			if err != nil {
				return source.MediaItem{}
			}
			root, _ = filepath.EvalSymlinks(absolute)
		}
		if root == "" {
			return source.MediaItem{}
		}
		item.Ref.Source.URI = root
		item.Ref.URI = filepath.Join(root, filepath.FromSlash(item.Ref.ID))
		if _, err := (library.MediaCatalog{ID: item.Ref.Source.ID, Directory: root}).PlaybackPath(item); err != nil {
			return source.MediaItem{}
		}
	}
	return item
}

func importState(path string, input io.Reader, out io.Writer, mappingPath ...string) error {
	mapFile := ""
	if len(mappingPath) > 0 {
		mapFile = mappingPath[0]
	}
	mapping, err := readRestoreMapping(mapFile)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 16<<20)
	if err != nil {
		return err
	}
	var state portableState
	if err = json.Unmarshal(data, &state); err != nil || state.Version != 1 {
		return fmt.Errorf("unsupported or invalid portable state")
	}
	queuePath, queue, err := openQueueState()
	if err != nil {
		return err
	}
	progressPath, positions, err := openMediaProgress()
	if err != nil {
		return err
	}
	for _, id := range slices.Concat(state.Favorites, state.Pinned, state.HiddenStations, state.ReducedStations) {
		if !filepath.IsLocal(id) || filepath.Base(id) != id {
			return fmt.Errorf("portable state contains an invalid marker ID")
		}
	}
	root := restoreLocalRoot()
	resolution, err := planRestoreResolution(state, mapping)
	if err != nil {
		return err
	}
	printRestoreResolution(out, resolution)
	reviewedState := state
	state.Saved = slices.Clone(state.Saved)
	restore := func(item source.MediaItem) source.MediaItem {
		return restoreMappedPortableItem(item, root, mapping)
	}
	skipped := 0
	var linksDir string
	var links []musicLink
	if len(state.MusicLinks) > 0 {
		linksDir, err = musicLinksDir()
		if err != nil {
			return err
		}
		links, skipped, err = planMusicLinkImport(linksDir, state.MusicLinks)
		if err != nil {
			return err
		}
	}
	preferences, err := reviewListeningPreferences(state, out)
	if err != nil {
		return err
	}
	collections, err := reviewCollections(state, restore, out)
	if err != nil {
		return err
	}
	recent, err := reviewRecentCollections(state, out)
	if err != nil {
		return err
	}
	extras, err := reviewPortablePreferences(state, out)
	if err != nil {
		return err
	}
	recent = append(recent, extras...)
	if err := printPortableDJSetDependencies(state, restore, out); err != nil {
		return err
	}
	for index, track := range state.Saved {
		state.Saved[index] = restoreSavedTrack(track, restore)
	}
	var upcoming []source.MediaItem
	existingCounts := make(map[string]int)
	for _, item := range queue.Upcoming {
		existingCounts[progressKey(item)]++
	}
	restoredQueue := restorePortableQueue(state.Upcoming, restore)
	skipped += len(state.Upcoming) - len(restoredQueue)
	for _, item := range restoredQueue {
		key := progressKey(item)
		if existingCounts[key] > 0 {
			existingCounts[key]--
			continue
		}
		upcoming = append(upcoming, item)
	}
	previousPositions := maps.Clone(positions)
	if positions == nil {
		positions = make(map[string]time.Duration)
	}
	positionCount := 0
	for _, position := range state.Positions {
		item := restore(position.Item)
		if !item.Valid() || position.Position <= 0 {
			skipped++
			continue
		}
		key := progressKey(item)
		if positions[key] == 0 {
			positions[key] = position.Position
			positionCount++
		}
	}
	fmt.Fprintf(out, "Review %d favorites, %d pinned intents, %d bookmarks, %d additional queue items, %d saved positions, and %d new music links. %d unavailable or invalid items skipped.\n",
		len(state.Favorites), len(state.Pinned), len(state.Saved), len(upcoming), positionCount, len(links), skipped)
	if input == nil {
		return nil
	}
	if approved, err := confirmTransfer(input, out); err != nil || !approved {
		return err
	}
	if err := saveRecovery("before portable restore"); err != nil {
		return err
	}
	currentMapping, err := readRestoreMapping(mapFile)
	if err != nil {
		return err
	}
	currentResolution, err := planRestoreResolution(reviewedState, currentMapping)
	if err != nil {
		return err
	}
	if !maps.Equal(mapping, currentMapping) || !reflect.DeepEqual(resolution, currentResolution) {
		return fmt.Errorf("station, provider, or library resolution changed during review; reopen the import")
	}
	_, currentQueue, err := openQueueState()
	if err != nil {
		return err
	}
	_, currentPositions, err := openMediaProgress()
	if err != nil {
		return err
	}
	if !sameQueue(queue, currentQueue) || !maps.Equal(previousPositions, currentPositions) {
		return fmt.Errorf("queue or progress changed during review; reopen the import to see current state")
	}
	favorites, err := radio.OpenUserFavorites()
	if err != nil {
		return err
	}
	pinned, err := radio.OpenUserPinnedIntents()
	if err != nil {
		return err
	}
	sink := observation.OpenUserListeningSink()
	if sink.Err() != nil {
		return sink.Err()
	}
	for _, id := range state.Favorites {
		if !favorites.Contains(id) {
			if err := favorites.Toggle(id); err != nil {
				return err
			}
		}
	}
	for _, id := range state.Pinned {
		if !pinned.Contains(id) {
			if err := pinned.Toggle(id); err != nil {
				return err
			}
		}
	}
	if len(state.Saved) > 0 {
		id := rand.Text()
		if _, err := fmt.Fprintf(out, "Saved-track import ID %s. Use dj state-undo-saved-tracks %s to review undo.\n", id, id); err != nil {
			return err
		}
		count, err := sink.ImportSavedTracks(id, state.Saved)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Imported %d saved tracks.\n", count)
	}
	if len(upcoming) > 0 {
		if err := withStateLock(queuePath, func() error {
			current, err := readQueueState(queuePath)
			if err != nil {
				return err
			}
			if !sameQueue(queue, current) {
				return errStateChanged
			}
			current.Upcoming = append(current.Upcoming, upcoming...)
			return saveStateJSON(queuePath, current)
		}); err != nil {
			return err
		}
	}
	if positionCount > 0 {
		if err := withStateLock(progressPath, func() error {
			current, err := readMediaProgress(progressPath)
			if err != nil {
				return err
			}
			if !maps.Equal(previousPositions, current) {
				return errStateChanged
			}
			return saveStateJSON(progressPath, positions)
		}); err != nil {
			return err
		}
	}

	for _, link := range links {
		err := writeStateJSON(filepath.Join(linksDir, link.filename()), link, false)
		if err != nil && !os.IsExist(err) {
			return err
		}
	}
	if err := preferences.save(); err != nil {
		return err
	}
	for _, entry := range collections {
		if err := writeStateJSON(entry.path, entry.data, false); err != nil && !os.IsExist(err) {
			return err
		}
	}
	for _, plan := range recent {
		if plan.write != nil {
			if err := plan.write(); err != nil {
				return err
			}
		}
	}
	_, err = fmt.Fprintln(out, "Portable state merged. Restart DJ MorseCode to load changes.")
	return err
}

func restoreSavedTrack(track observation.SavedTrack, restore func(source.MediaItem) source.MediaItem) observation.SavedTrack {
	track.Media = restore(track.Media)
	track.Alternates = portableSavedCopies(track.Alternates, restore)
	if !track.Media.Valid() && len(track.Alternates) > 0 {
		track.Media, track.Alternates = track.Alternates[0], track.Alternates[1:]
	}
	return track
}

func undoPortableSavedTracks(args []string, input io.Reader, out io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: dj state-undo-saved-tracks IMPORT_ID")
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	plan, err := sink.PreviewSavedTrackImportUndo(args[0])
	if err != nil {
		return err
	}
	if plan.Count == 0 {
		_, err := fmt.Fprintln(out, "No saved-track import entries match that ID.")
		return err
	}
	fmt.Fprintf(out, "Review removal of %d saved-track import entries. Later changes and listening history are preserved.\n", plan.Count)
	if approved, err := confirmTransfer(input, out, "undo the saved-track import"); err != nil || !approved {
		return err
	}
	if err := sink.ApplyDeletion(plan); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Saved-track import undone.")
	return err
}

func confirmTransfer(input io.Reader, out io.Writer, action ...string) (bool, error) {
	verb := "merge"
	if len(action) > 0 {
		verb = action[0]
	}
	fmt.Fprintf(out, "Type yes to %s or press Enter to cancel.\n", verb)
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return false, scanner.Err()
	}
	return strings.EqualFold(strings.TrimSpace(scanner.Text()), "yes"), nil
}

type opmlOutline struct {
	Text     string        `xml:"text,attr"`
	URL      string        `xml:"xmlUrl,attr,omitempty"`
	Children []opmlOutline `xml:"outline"`
}
type opmlFile struct {
	XMLName  xml.Name      `xml:"opml"`
	Version  string        `xml:"version,attr"`
	FeedList []opmlOutline `xml:"body>outline"`
}

func exportOPML(path string) error {
	_, feeds, err := openPodcastSubscriptions()
	if err != nil {
		return err
	}
	doc := opmlFile{Version: "2.0"}
	for _, feed := range feeds {
		address := feed.URL
		if feed.PublisherURL != "" {
			address = feed.PublisherURL
		}
		if u, err := podcast.WebURL(address, nil); err == nil && u.RawQuery == "" {
			doc.FeedList = append(doc.FeedList, opmlOutline{Text: feed.Title, URL: u.String()})
		}
	}
	file, err := stateFile(path)
	if err != nil {
		return err
	}
	encoder := xml.NewEncoder(file)
	encoder.Indent("", "  ")
	return finishStateExport(file, encoder.Encode(doc))
}

func importOPML(path string, input io.Reader, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, 2<<20)
	if err != nil {
		return err
	}
	var doc opmlFile
	if err = xml.Unmarshal(data, &doc); err != nil {
		return err
	}
	destination, feeds, err := openPodcastSubscriptions()
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, feed := range feeds {
		seen[feed.URL] = true
	}
	previous := slices.Clone(feeds)
	originalCount := len(feeds)
	var walk func([]opmlOutline)
	walk = func(items []opmlOutline) {
		for _, outline := range items {
			if address, err := podcast.WebURL(outline.URL, nil); err == nil && address.RawQuery == "" && !seen[address.String()] {
				name := strings.TrimSpace(outline.Text)
				if name == "" {
					name = address.Hostname()
				}
				feeds = append(feeds, podcastSubscription{Title: name, URL: address.String()})
				seen[address.String()] = true
				fmt.Fprintln(out, "Follow "+ui.PlainLine(name))
			}
			walk(outline.Children)
		}
	}
	walk(doc.FeedList)
	fmt.Fprintf(out, "Review %d new podcast subscriptions.\n", len(feeds)-originalCount)
	if approved, err := confirmTransfer(input, out); err != nil || !approved {
		return err
	}
	return saveReviewedPreference(destination, func() ([]podcastSubscription, error) {
		return readOptionalJSON[[]podcastSubscription](destination)
	}, previous, feeds)
}

func portableSavedCopies(items []source.MediaItem, convert func(source.MediaItem) source.MediaItem) []source.MediaItem {
	var result []source.MediaItem
	for _, item := range items {
		if converted := convert(item); converted.Valid() {
			result = append(result, converted)
		}
	}
	return result
}

func stateImportInput(command string) io.Reader {
	if command == "state-preview" {
		return nil
	}
	return os.Stdin
}
