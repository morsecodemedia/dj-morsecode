package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"golang.org/x/sys/unix"
)

type offlineMigrationRow struct {
	ID        string
	Item      source.MediaItem
	Integrity offlineIntegrity
	Protected bool
	Publisher offlineEpisodeMetadata `json:",omitzero"`
}

type offlineMigrationManifest struct {
	Version  int
	Episodes []offlineMigrationRow
}

func offlineMigrationCLI(args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("use offline-migration export DIR ID... or offline-migration preview|import DIR")
	}
	dir := args[1]
	manifestPath := filepath.Join(dir, "offline-manifest.json")
	if args[0] == "export" {
		if len(args) < 3 || len(args) > 102 {
			return fmt.Errorf("choose 1–100 download IDs from offline-audit")
		}
		items, err := downloadedEpisodes()
		if err != nil {
			return err
		}
		manifest := offlineMigrationManifest{Version: 1}
		var paths []string
		seen := map[string]bool{}
		for _, id := range args[2:] {
			if seen[id] {
				continue
			}
			seen[id] = true
			i := slices.IndexFunc(items, func(item source.MediaItem) bool {
				path, _ := podcastDownloadPath(item)
				return filepath.Base(path) == id+".audio"
			})
			if i < 0 {
				return fmt.Errorf("download %q has no completed episode", id)
			}
			item := items[i]
			path, _ := podcastDownloadPath(item)
			integrity, err := inspectOfflineFile(path)
			if err != nil {
				return err
			}
			manifest.Episodes = append(manifest.Episodes, offlineMigrationRow{id, item, integrity, episodeProtected(item), readOfflineEpisodeMetadata(item)})
			paths = append(paths, path)
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		for i, row := range manifest.Episodes {
			dest := filepath.Join(dir, row.ID+".audio")
			if err := copyMigrationAudio(paths[i], dest, row.Integrity); err != nil {
				return err
			}
		}
		if err := writeStateJSON(manifestPath, manifest, false); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Exported %d verified offline episodes.\n", len(manifest.Episodes))
		return err
	}
	if len(args) != 2 || args[0] != "preview" && args[0] != "import" {
		return fmt.Errorf("choose export, preview, or import")
	}
	manifest, err := readOfflineAuditFile[offlineMigrationManifest](manifestPath, 32<<20)
	if err != nil {
		return err
	}
	if manifest.Version != 1 || len(manifest.Episodes) < 1 || len(manifest.Episodes) > 100 {
		return fmt.Errorf("invalid offline migration manifest")
	}
	destination, err := podcastDownloadDir()
	if err != nil {
		return err
	}
	if args[0] == "import" {
		if err := os.MkdirAll(destination, 0700); err != nil {
			return err
		}
	}
	var planned []offlineMigrationRow
	var bytes int64
	seen := map[string]bool{}
	for _, row := range manifest.Episodes {
		path, err := podcastDownloadPath(row.Item)
		if err != nil || filepath.Base(path) != row.ID+".audio" || seen[row.ID] {
			return fmt.Errorf("invalid episode identity in offline manifest")
		}
		seen[row.ID] = true
		integrity, err := inspectOfflineFile(filepath.Join(dir, row.ID+".audio"))
		if err != nil || integrity != row.Integrity {
			return fmt.Errorf("offline asset %q does not match the manifest", row.ID)
		}
		if _, err := os.Lstat(path); err == nil {
			fmt.Fprintf(out, "Keep existing episode %q.\n", row.Item.Title)
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		planned = append(planned, row)
		bytes += integrity.Size
		fmt.Fprintf(out, "Restore %q · %d bytes\n", row.Item.Title, integrity.Size)
	}
	used, err := offlineDiskUsage(destination)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d audio bytes required · %d bytes available under the offline budget.\n", bytes, max(0, podcastBudget()-used))
	if args[0] == "preview" || len(planned) == 0 {
		return nil
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(destination, &fs); err != nil {
		return err
	}
	if bytes > podcastBudget()-used || uint64(bytes) > uint64(fs.Bavail)*uint64(fs.Bsize) {
		return fmt.Errorf("insufficient offline space")
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	for _, row := range planned {
		if err := installMigratedEpisode(dir, destination, row); err != nil {
			return fmt.Errorf("restore %q: %w", row.Item.Title, err)
		}
	}
	_, err = fmt.Fprintf(out, "Restored %d episodes.\n", len(planned))
	return err
}

func copyMigrationAudio(sourcePath, dest string, expected offlineIntegrity) error {
	info, err := os.Lstat(sourcePath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != expected.Size {
		return errStateChanged
	}
	src, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer src.Close()
	opened, err := src.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return errStateChanged
	}
	target, err := stateFile(dest)
	if err != nil {
		return err
	}
	_, writeErr := io.CopyN(target, src, expected.Size)
	err = errors.Join(writeErr, target.Sync(), target.Close())
	if err != nil {
		return err
	}
	integrity, err := inspectOfflineFile(dest)
	if err != nil || integrity != expected {
		return fmt.Errorf("audio changed during migration")
	}
	return nil
}

func installMigratedEpisode(bundle, root string, row offlineMigrationRow) error {
	temp, err := os.MkdirTemp(root, ".offline-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	staged := filepath.Join(temp, "audio")
	if err := copyMigrationAudio(filepath.Join(bundle, row.ID+".audio"), staged, row.Integrity); err != nil {
		return err
	}
	path := filepath.Join(root, row.ID+".audio")
	return withStateLock(path+".download", func() error {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return errStateChanged
		}
		if err := installEpisodeDownload(staged, path, row.Integrity.Size, row.Item); err != nil {
			return err
		}
		if row.Protected {
			if err := saveStateJSON(path+".keep", true); err != nil {
				return err
			}
		}
		if len(row.Publisher.Transcript.Cues) > 0 || len(row.Publisher.Chapters) > 0 {
			if err := writeOfflineEpisodeMetadata(path, row.Publisher); err != nil {
				return err
			}
		}
		return nil
	})
}
