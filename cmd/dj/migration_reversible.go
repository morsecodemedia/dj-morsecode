package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"golang.org/x/sys/unix"
)

const reversibleMigrationLimit = 32 << 20
const reversibleMigrationStageEnv = "DJ_MORSECODE_REVERSIBLE_STAGE"
const reversibleSavedTrackReviewFile = "review-saved-tracks.json"
const reversiblePortableStateFile = "review-portable-state.json"
const migrationQueueFile = "media-queue.json"
const migrationQueueOwnerFile = migrationQueueFile + ".playback.json"

var reversibleMigrationFiles = []string{"stations.json", "stations.json.undo", "stations.json.history",
	radioEndpointOffsetsFile, radioCalibrationHistoryFile, "podcasts.json"}

type reversibleMigration struct {
	Manifest            migrationManifest
	Bundle, Destination string
	Device, Inode       uint64
	Before, After       map[string][]byte
	Installed           map[string]migrationFileIdentity `json:",omitempty"`
	SavedTrackImport    string                           `json:",omitempty"`
	RollbackStarted     bool
}

type migrationFileIdentity struct {
	Device, Inode uint64
	Modified      time.Time
}

func identifyMigrationFile(path string) (migrationFileIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return migrationFileIdentity{}, err
	}
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return migrationFileIdentity{}, err
	}
	return migrationFileIdentity{Device: uint64(stat.Dev), Inode: stat.Ino, Modified: info.ModTime()}, nil
}

func reversibleMigrationCLI(action, bundle string, in io.Reader, out io.Writer) error {
	bundle, err := filepath.Abs(bundle)
	if err != nil {
		return err
	}
	bundle, err = filepath.EvalSymlinks(bundle)
	if err != nil {
		return err
	}
	root, err := appConfigPath(".")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "migrations")
	receiptPath := filepath.Join(dir, fmt.Sprintf("%x.reversible", sha256.Sum256([]byte(bundle))))
	return withStateLock(filepath.Join(dir, "apply"), func() error {
		manifest, err := readMigrationManifest(bundle)
		if err != nil {
			return err
		}
		var stat unix.Stat_t
		if err := unix.Stat(root, &stat); err != nil {
			return err
		}
		receipt := reversibleMigration{Manifest: manifest, Bundle: bundle, Destination: root, Device: uint64(stat.Dev), Inode: stat.Ino}
		if action == "rollback" {
			saved, err := readOfflineAuditFile[reversibleMigration](receiptPath, 3*reversibleMigrationLimit)
			if err != nil {
				return fmt.Errorf("read reversible migration receipt: %w", err)
			}
			if !reflect.DeepEqual(saved.Manifest, manifest) || saved.Bundle != bundle || saved.Destination != root || saved.Device != receipt.Device || saved.Inode != receipt.Inode {
				return fmt.Errorf("migration receipt does not match this bundle and destination")
			}
			return rollbackReversibleMigration(root, receiptPath, saved, in, out)
		}
		if _, err := os.Lstat(receiptPath); err == nil {
			return fmt.Errorf("reversible receipt already exists; review rollback before applying again")
		} else if !os.IsNotExist(err) {
			return err
		}
		return applyReversibleMigration(root, receiptPath, receipt, in, out)
	})
}

func applyReversibleMigration(root, receiptPath string, receipt reversibleMigration, in io.Reader, out io.Writer) error {
	bundle, err := stageMigrationFiles(receipt.Bundle, receipt.Manifest)
	if err != nil {
		return err
	}
	defer os.RemoveAll(bundle)
	bundle, err = filepath.EvalSymlinks(bundle)
	if err != nil {
		return err
	}
	if err := saveStateJSON(filepath.Join(bundle, "manifest.json"), receipt.Manifest); err != nil {
		return err
	}
	editions, err := readOfflineAuditFile[listeningEditionsBundle](filepath.Join(bundle, "editions.json"), 16<<20)
	if err != nil {
		return err
	}
	names := slices.Clone(reversibleMigrationFiles)
	for name, data := range editions.Files {
		if err := validateEditionEntry(name, data); err != nil {
			return err
		}
		names = append(names, name)
	}
	tracks, state, err := planReversiblePortableState(bundle)
	if err != nil {
		return err
	}
	dirs := reversiblePortableDirectories(state)
	hasStagedState := len(dirs)+len(state.Upcoming)+len(state.Positions)+len(state.ListeningProfiles)+len(state.FollowedShows)+
		len(state.PodcastRules)+len(state.SmartRules)+len(state.SetRecaps) > 0
	if hasStagedState {
		names = append(names, reversiblePortableFiles...)
		paths, err := collectReversiblePortablePaths(root, dirs)
		if err != nil {
			return err
		}
		names = append(names, paths...)
	}
	slices.Sort(names)
	names = slices.Compact(names)
	before, err := snapshotReversibleFiles(root, names)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "dj-reversible-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tmp, err = filepath.EvalSymlinks(tmp)
	if err != nil {
		return err
	}
	config, cache := filepath.Join(tmp, "config"), filepath.Join(tmp, "cache")
	if runtime.GOOS == "darwin" {
		config, cache = filepath.Join(tmp, "Library", "Application Support"), filepath.Join(tmp, "Library", "Caches")
	}
	staged := filepath.Join(config, "dj-morsecode")
	if err := os.MkdirAll(staged, 0700); err != nil {
		return err
	}
	if err := installReversibleFiles(staged, before); err != nil {
		return err
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return err
	}
	downloads, err := downloadedEpisodes()
	if err != nil {
		return err
	}
	if feeds == nil {
		feeds = make(map[string]podcast.Feed)
	}
	for _, episode := range downloads {
		key := episode.Ref.Source.URI
		entry := feeds[key]
		entry.Episodes = append(entry.Episodes, episode)
		feeds[key] = entry
	}
	if len(feeds) > 0 {
		if err := saveStateJSON(filepath.Join(cache, "dj-morsecode", "podcast-feeds.json"), feeds); err != nil {
			return err
		}
	}
	if hasStagedState {
		config, err := snapshotReversibleFiles(root, []string{"remote-libraries.json"})
		if err != nil {
			return err
		}
		if err := installReversibleFiles(staged, config); err != nil {
			return err
		}
		if err := saveStateJSON(filepath.Join(staged, reversiblePortableStateFile), state); err != nil {
			return err
		}
	}
	savedTrackReviewPath := filepath.Join(staged, reversibleSavedTrackReviewFile)
	if err := saveStateJSON(savedTrackReviewPath, len(tracks)); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, "migration-manifest", "_review-reversible", bundle)
	cmd.Env = append(os.Environ(), "HOME="+tmp, "XDG_CONFIG_HOME="+config, "XDG_CACHE_HOME="+cache,
		"DJ_MORSECODE_MUSIC_DIR="+configuredMusicDirectory(), reversibleMigrationStageEnv+"="+staged)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
	fmt.Fprintln(out, "Reviewing catalog, portable listening state, calibration, listening editions, and podcast subscriptions.")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("reversible migration review did not complete: %w", err)
	}
	hash := sha256.Sum256([]byte(bundle))
	review, err := readOfflineAuditFile[migrationReceipt](filepath.Join(staged, "migrations", fmt.Sprintf("%x.json", hash)), 64<<10)
	if err != nil {
		return err
	}
	if review.Next != len(migrationFiles) || review.InProgress {
		fmt.Fprintln(out, "Review paused. No destination files were changed.")
		return nil
	}
	if len(tracks) > 0 {
		receipt.SavedTrackImport = rand.Text()
	}
	stagedNames, err := collectReversiblePortablePaths(staged, dirs)
	if err != nil {
		return err
	}
	names = slices.Concat(names, stagedNames)
	slices.Sort(names)
	names = slices.Compact(names)
	if len(names) > maxReversibleMigrationFiles {
		return fmt.Errorf("reversible migration covers more than %d files", maxReversibleMigrationFiles)
	}
	after, err := snapshotReversibleFiles(staged, names)
	if err != nil {
		return err
	}
	receipt.Before, receipt.After = make(map[string][]byte), make(map[string][]byte)
	for _, name := range names {
		if sameMigrationFile(before[name], after[name]) {
			continue
		}
		if data, ok := before[name]; ok {
			receipt.Before[name] = data
		}
		if data, ok := after[name]; ok {
			receipt.After[name] = data
		}
	}
	if len(receipt.Before)+len(receipt.After) == 0 && receipt.SavedTrackImport == "" {
		fmt.Fprintln(out, "The reviewed bundle makes no changes.")
		return nil
	}
	changed := reversibleChangedNames(receipt)
	return withReversibleMigrationLocks(root, changed, func() error {
		latest, err := snapshotReversibleFiles(root, names)
		if err != nil {
			return err
		}
		if !maps.EqualFunc(latest, before, bytes.Equal) {
			return errStateChanged
		}
		// Persist both states before writing anything to the destination.
		receipt.RollbackStarted = true
		if err := saveStateJSON(receiptPath, receipt); err != nil {
			return err
		}
		if err := applyRecoveryFiles(root, changed, receipt.Before, receipt.After, writeReversibleFile); err != nil {
			return fmt.Errorf("migration interrupted; use migration-manifest rollback: %w", err)
		}
		saved := 0
		if receipt.SavedTrackImport != "" {
			saved, err = observation.OpenUserListeningSink().ImportSavedTracks(receipt.SavedTrackImport, tracks)
			if err != nil {
				return fmt.Errorf("saved-track import interrupted; use migration-manifest rollback: %w", err)
			}
		}
		receipt.Installed = make(map[string]migrationFileIdentity, len(receipt.After))
		for name := range receipt.After {
			identity, err := identifyMigrationFile(filepath.Join(root, name))
			if err != nil {
				return fmt.Errorf("inspect migrated file %q: %w", name, err)
			}
			receipt.Installed[name] = identity
		}
		receipt.RollbackStarted = false
		if err := saveStateJSON(receiptPath, receipt); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Applied %d reviewed files and added %d saved tracks. A rollback receipt is available.\n", len(changed), saved)
		return err
	})
}

func planReversiblePortableState(bundle string) ([]observation.SavedTrack, portableState, error) {
	state, err := readOfflineAuditFile[portableState](filepath.Join(bundle, "state.json"), 16<<20)
	if err != nil {
		return nil, portableState{}, err
	}
	if state.Version != 1 {
		return nil, portableState{}, fmt.Errorf("unsupported portable state version")
	}
	saved := state.Saved
	state.Saved = nil
	if len(saved) == 0 {
		return nil, state, nil
	}
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return nil, portableState{}, err
	}
	musicRoot := restoreLocalRoot()
	restore := func(item source.MediaItem) source.MediaItem { return restorePortableItem(item, musicRoot) }
	var tracks []observation.SavedTrack
	for _, track := range saved {
		if strings.TrimSpace(track.Title) != "" && !sink.IsTrackSaved(track.Artist, track.Title) {
			tracks = append(tracks, restoreSavedTrack(track, restore))
		}
	}
	return tracks, state, nil
}

func reviewReversiblePortableState(root string, in io.Reader, out io.Writer) error {
	count, err := readOfflineAuditFile[int](filepath.Join(root, reversibleSavedTrackReviewFile), 4096)
	if err != nil {
		return err
	}
	if count > 0 {
		fmt.Fprintf(out, "This review includes up to %d new saved tracks from portable state.\n", count)
	}
	portable := filepath.Join(root, reversiblePortableStateFile)
	switch _, err := os.Stat(portable); {
	case err == nil:
		return importState(portable, in, out)
	case os.IsNotExist(err):
		if count > 0 {
			// The shared migration reader records the confirmation.
			_, err = confirmTransfer(in, out, "include saved tracks")
			return err
		}
		return nil
	default:
		return err
	}
}

func withReversibleMigrationLocks(root string, changed []string, update func() error) error {
	// The exclusive profile lock covers the portable stores. Also check the
	// durable queue lease, which can outlive the process that acquired it.
	if !slices.Contains(changed, migrationQueueFile) {
		return update()
	}
	ownerPath := filepath.Join(root, migrationQueueOwnerFile)
	// Playback acquires its ownership lock before touching the queue.
	return withStateLock(ownerPath, func() error {
		owner, err := readOptionalJSON[queueOwner](ownerPath)
		if err != nil {
			return err
		}
		if owner.ID != "" && time.Since(owner.Updated) < queueOwnerTimeout {
			return fmt.Errorf("queue playback has an active owner; stop queue playback before applying or rolling back")
		}
		return update()
	})
}

func rollbackReversibleMigration(root, receiptPath string, receipt reversibleMigration, in io.Reader, out io.Writer) error {
	names := reversibleChangedNames(receipt)
	if len(names) == 0 && receipt.SavedTrackImport == "" || len(names) > maxReversibleMigrationFiles {
		return fmt.Errorf("invalid reversible migration receipt")
	}
	for _, name := range names {
		if !slices.Contains(reversibleMigrationFiles, name) && !reversiblePortablePath(name) {
			data := receipt.After[name]
			if data == nil {
				data = receipt.Before[name]
			}
			if err := validateEditionEntry(name, data); err != nil {
				return err
			}
		}
	}
	check := func(current map[string][]byte) error {
		for _, name := range names {
			v := current[name]
			if !sameMigrationFile(v, receipt.After[name]) && !(receipt.RollbackStarted && sameMigrationFile(v, receipt.Before[name])) {
				return fmt.Errorf("rollback %s: %w", name, errStateChanged)
			}
			if identity, ok := receipt.Installed[name]; ok && !receipt.RollbackStarted {
				actual, err := identifyMigrationFile(filepath.Join(root, name))
				if err != nil || actual.Device != identity.Device || actual.Inode != identity.Inode || !actual.Modified.Equal(identity.Modified) {
					return fmt.Errorf("rollback %s: %w", name, errStateChanged)
				}
			}
		}
		return nil
	}
	current, err := snapshotReversibleFiles(root, names)
	if err != nil {
		return err
	}
	if err := check(current); err != nil {
		return err
	}
	for _, name := range names {
		if sameMigrationFile(current[name], receipt.Before[name]) {
			continue
		}
		action := "Restore"
		if receipt.Before[name] == nil {
			action = "Remove"
		}
		fmt.Fprintln(out, action, name)
	}
	var savedTracks *observation.ListeningSink
	var savedUndo observation.HistoryDeletion
	if receipt.SavedTrackImport != "" {
		savedTracks = observation.OpenUserListeningSink()
		savedUndo, err = savedTracks.PreviewSavedTrackImportUndo(receipt.SavedTrackImport)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Remove %d saved-track entries written by this migration.\n", savedUndo.Count)
	}
	ok, err := confirmTransfer(in, out, "roll back the migration")
	if err != nil || !ok {
		return err
	}
	return withReversibleMigrationLocks(root, names, func() error {
		latest, err := snapshotReversibleFiles(root, names)
		if err != nil {
			return err
		}
		if !maps.EqualFunc(latest, current, bytes.Equal) {
			return errStateChanged
		}
		if err := check(latest); err != nil {
			return err
		}
		receipt.RollbackStarted = true
		if err := saveStateJSON(receiptPath, receipt); err != nil {
			return err
		}
		if err := applyRecoveryFiles(root, names, latest, receipt.Before, writeReversibleFile); err != nil {
			return err
		}
		if savedUndo.Count > 0 {
			if err := savedTracks.ApplyDeletion(savedUndo); err != nil {
				return fmt.Errorf("saved-track undo needs a new rollback review: %w", err)
			}
		}
		if err := os.Remove(receiptPath); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Reviewed migration rolled back.")
		return err
	})
}

func reversibleChangedNames(receipt reversibleMigration) []string {
	names := slices.Concat(slices.Collect(maps.Keys(receipt.Before)), slices.Collect(maps.Keys(receipt.After)))
	slices.Sort(names)
	return slices.Compact(names)
}

func sameMigrationFile(a, b []byte) bool {
	return (a == nil) == (b == nil) && bytes.Equal(a, b)
}

func snapshotReversibleFiles(root string, names []string) (map[string][]byte, error) {
	result := make(map[string][]byte)
	remaining := int64(reversibleMigrationLimit)
	for _, name := range names {
		if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name {
			return nil, errors.New("invalid migration destination path")
		}
		path := filepath.Join(root, name)
		// Refuse symlinked parents as well as symlinked files.
		for dir := filepath.Dir(path); dir != root; dir = filepath.Dir(dir) {
			entry, err := os.Lstat(dir)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || !entry.IsDir() {
				return nil, fmt.Errorf("invalid migration directory for %q", name)
			}
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || info.Size() > remaining {
			return nil, fmt.Errorf("invalid or oversized migration destination %q", name)
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		opened, err := file.Stat()
		if err != nil || !os.SameFile(info, opened) {
			file.Close()
			return nil, errStateChanged
		}
		data, err := io.ReadAll(io.LimitReader(file, remaining+1))
		file.Close()
		if err != nil || int64(len(data)) != info.Size() {
			return nil, errStateChanged
		}
		if data == nil {
			data = []byte{}
		}
		result[name] = data
		remaining -= int64(len(data))
	}
	return result, nil
}

func installReversibleFiles(root string, files map[string][]byte) error {
	for name, data := range files {
		if err := writeReversibleFile(filepath.Join(root, name), data); err != nil {
			return err
		}
	}
	return nil
}

func writeReversibleFile(path string, data []byte) error {
	if data == nil {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return restoreRecoveryBytes(path, data)
}
