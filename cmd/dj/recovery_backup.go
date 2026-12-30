package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const recoveryLimit = 16 << 20
const recoveryKeep = 8

var recoveryFiles = []string{
	"setup.json", "shortcuts.json", "stations.json", "media-queue.json", "media-progress.json",
	"home-layout.json", "station-variety.json", "audio-leveling.json", "spoken-speed.json",
	"listening-profiles.json", "history-retention.json", "followed-radio-shows.json",
	"podcasts.json", "smart-queues.json", "local-relinks.json", "external-catalogs.json",
	"dj-schedule.json", "show-reminders.json", "podcast-cleanup.json", "spoken-preferences.json",
	"remote-libraries.json", "audiobook-parts.json", radioLyricOffsetsFile, radioEndpointOffsetsFile, recordingLyricOffsetsFile, recordingLyricChoicesFile, radioPublisherSourcesFile, "station-endpoint-recovery.json", "station-rotation-constraints.json", "schedule-exceptions.json", radioCalibrationHistoryFile, lyricCoverageRetentionFile, reviewedEditionFile, podcastEpisodeAliasesFile,
}

type recoverySnapshot struct {
	Version int
	Created time.Time
	Reason  string
	Files   map[string][]byte
}

func collectRecovery(root string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	remaining := int64(recoveryLimit)
	for _, name := range recoveryFiles {
		path := filepath.Join(root, name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("recovery source is not a regular file: %s", name)
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(file, remaining+1))
		file.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > remaining {
			return nil, errors.New("recovery snapshot exceeds 16 MiB")
		}
		remaining -= int64(len(data))
		files[name] = data
	}
	return files, nil
}

func readRecovery(path string) (recoverySnapshot, error) {
	file, err := os.Open(path)
	if err != nil {
		return recoverySnapshot{}, err
	}
	defer file.Close()
	var snapshot recoverySnapshot
	decoder := json.NewDecoder(io.LimitReader(file, 2*recoveryLimit))
	if err := decoder.Decode(&snapshot); err != nil || snapshot.Version != 1 || len(snapshot.Files) == 0 {
		return recoverySnapshot{}, errors.New("invalid recovery snapshot")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return recoverySnapshot{}, errors.New("invalid trailing recovery data")
	}
	total := 0
	for name, data := range snapshot.Files {
		total += len(data)
		if !slices.Contains(recoveryFiles, name) || !json.Valid(data) || total > recoveryLimit {
			return recoverySnapshot{}, errors.New("invalid recovery file")
		}
	}
	return snapshot, nil
}

func recoveryNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasPrefix(entry.Name(), "snapshot-") && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

func saveRecovery(reason string) error {
	dir, err := appConfigPath("recovery")
	if err != nil {
		return err
	}
	return withFileLock(filepath.Join(dir, "backup.lock"), func() error {
		files, err := collectRecovery(filepath.Dir(dir))
		maps.DeleteFunc(files, func(_ string, data []byte) bool { return !json.Valid(data) })
		if err != nil || len(files) == 0 {
			return err
		}
		names, err := recoveryNames(dir)
		if err != nil {
			return err
		}
		if len(names) > 0 {
			previous, err := readRecovery(filepath.Join(dir, names[len(names)-1]))
			if err == nil && maps.EqualFunc(files, previous.Files, bytes.Equal) {
				return nil
			}
		}
		now := time.Now().UTC()
		path := filepath.Join(dir, "snapshot-"+now.Format("20060102T150405.000000000Z")+".json")
		if err := writeStateJSON(path, recoverySnapshot{1, now, reason, files}, false); err != nil {
			return err
		}
		for _, name := range names[:max(0, len(names)+1-recoveryKeep)] {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}

func listRecovery(out io.Writer) error {
	dir, err := appConfigPath("recovery")
	if err != nil {
		return err
	}
	names, err := recoveryNames(dir)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Fprintln(out, "No recovery snapshots yet.")
	}
	for i := len(names) - 1; i >= 0; i-- {
		snapshot, err := readRecovery(filepath.Join(dir, names[i]))
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s · %s · %d files\n", names[i], snapshot.Reason, len(snapshot.Files))
	}
	return nil
}

func restoreRecovery(name string, input io.Reader, out io.Writer, selected ...string) error {
	dir, err := appConfigPath("recovery")
	if err != nil {
		return err
	}
	names, err := recoveryNames(dir)
	if err != nil {
		return err
	}
	if !slices.Contains(names, name) {
		return errors.New("choose a snapshot from dj recovery-list")
	}
	snapshot, err := readRecovery(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	root := filepath.Dir(dir)
	current, err := collectRecovery(root)
	if err != nil {
		return err
	}
	for _, file := range selected {
		if _, ok := snapshot.Files[file]; !ok {
			return fmt.Errorf("snapshot does not contain %q", file)
		}
	}
	var changed []string
	for _, file := range slices.Sorted(maps.Keys(snapshot.Files)) {
		if (len(selected) == 0 || slices.Contains(selected, file)) && !bytes.Equal(current[file], snapshot.Files[file]) {
			changed = append(changed, file)
			fmt.Fprintln(out, "Restore "+file)
			if err := validateRecoveryFile(file, snapshot.Files[file], snapshot.Files, selected, out); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
	}
	if len(changed) == 0 {
		fmt.Fprintln(out, "These files already match the snapshot.")
		return nil
	}
	if input == nil {
		return nil
	}
	approved, err := confirmTransfer(input, out)
	if err != nil || !approved {
		return err
	}
	if err := saveRecovery("before recovery restore"); err != nil {
		return err
	}
	if err := withRecoveryLocks(root, changed, func() error {
		latest, err := collectRecovery(root)
		if err != nil {
			return err
		}
		for _, file := range changed {
			if !bytes.Equal(latest[file], current[file]) {
				return fmt.Errorf("restore %s: %w", file, errStateChanged)
			}
		}
		return applyRecoveryFiles(root, changed, current, snapshot.Files, restoreRecoveryBytes)
	}); err != nil {
		return err
	}
	fmt.Fprintln(out, "Recovery restored. Restart DJ MorseCode to load the files.")
	return nil
}

func applyRecoveryFiles(root string, names []string, current, snapshot map[string][]byte, write func(string, []byte) error) error {
	for i, name := range names {
		if err := write(filepath.Join(root, name), snapshot[name]); err != nil {
			failure := fmt.Errorf("restore %s: %w", name, err)
			for _, restored := range slices.Backward(names[:i]) {
				path := filepath.Join(root, restored)
				var rollback error
				if original, existed := current[restored]; existed {
					rollback = write(path, original)
				} else {
					rollback = os.Remove(path)
				}
				if rollback != nil {
					failure = errors.Join(failure, fmt.Errorf("rollback %s: %w", restored, rollback))
				}
			}
			return failure
		}
	}
	return nil
}

func withRecoveryLocks(root string, names []string, restore func() error) error {
	if len(names) == 0 {
		return restore()
	}
	return withStateLock(filepath.Join(root, names[0]), func() error {
		return withRecoveryLocks(root, names[1:], restore)
	})
}

func restoreRecoveryBytes(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".restore-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func validateRecoveryFile(name string, data []byte, snapshot map[string][]byte, selected []string, out io.Writer) error {
	switch name {
	case "setup.json":
		var settings setupSettings
		if err := json.Unmarshal(data, &settings); err != nil {
			return err
		}
		if settings.MusicDirectory != "" {
			info, err := os.Stat(settings.MusicDirectory)
			if err != nil || !info.IsDir() {
				fmt.Fprintln(out, "  Saved music folder is unavailable. Select another file to leave current setup in place.")
			}
		}
	case "media-queue.json":
		var queue queueState
		if len(bytes.TrimSpace(data)) > 0 && bytes.TrimSpace(data)[0] == '[' {
			if err := json.Unmarshal(data, &queue.Upcoming); err != nil {
				return err
			}
		} else if err := json.Unmarshal(data, &queue); err != nil {
			return err
		}
		m := model{}
		m.MusicRoots, _ = configuredLocalLibraries()
		m.MusicDirectory = configuredMusicDirectory()
		if len(selected) == 0 || slices.Contains(selected, "setup.json") {
			var settings setupSettings
			if json.Unmarshal(snapshot["setup.json"], &settings) == nil && os.Getenv("DJ_MORSECODE_MUSIC_DIR") == "" {
				m.MusicDirectory = settings.MusicDirectory
			}
		}
		for _, item := range queue.Upcoming {
			if !item.Valid() {
				return errors.New("queue contains an invalid reference")
			}
			if item.Ref.Source.Kind == source.KindLocal {
				if _, err := m.localPlaybackPath(item); err != nil {
					fmt.Fprintf(out, "  Unavailable local queue item %q\n", item.Ref.ID)
				}
			}
		}
	}
	return nil
}

func rehearseRecovery(name string, out io.Writer) error {
	dir, err := appConfigPath("recovery")
	if err != nil {
		return err
	}
	names, err := recoveryNames(dir)
	if err != nil {
		return err
	}
	if !slices.Contains(names, name) {
		return errors.New("choose a snapshot from dj recovery-list")
	}
	snapshot, err := readRecovery(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return rehearseRecoverySnapshot(snapshot, out)
}

func rehearseRecoverySnapshot(snapshot recoverySnapshot, out io.Writer) error {
	root, err := os.MkdirTemp("", "dj-recovery-rehearsal-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	names := slices.Sorted(maps.Keys(snapshot.Files))
	for _, name := range names {
		if !slices.Contains(recoveryFiles, name) || !json.Valid(snapshot.Files[name]) {
			return fmt.Errorf("invalid recovery file %q", name)
		}
		if err := validateRecoveryFile(name, snapshot.Files[name], snapshot.Files, nil, out); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := applyRecoveryFiles(root, names, nil, snapshot.Files, restoreRecoveryBytes); err != nil {
		return err
	}
	rehearsed, err := collectRecovery(root)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !bytes.Equal(rehearsed[name], snapshot.Files[name]) {
			return fmt.Errorf("rehearsed file %q differs", name)
		}
	}
	if err := reopenRecoveryFiles(root, rehearsed, out); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Recovery rehearsal verified %d files in an isolated temporary directory and reopened their records.\n", len(names))
	return err
}
