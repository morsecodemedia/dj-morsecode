package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type migrationArtifact struct {
	Name   string
	Bytes  int64
	SHA256 [32]byte
}

type migrationManifest struct {
	Version int
	Files   []migrationArtifact
}

var migrationFiles = []string{"catalog.json", "state.json", "calibration.json", "editions.json", "subscriptions.opml"}

func snapshotMigrationFile(dir, name string) (migrationArtifact, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return migrationArtifact{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return migrationArtifact{}, fmt.Errorf("invalid migration artifact %q", name)
	}
	f, err := os.Open(path)
	if err != nil {
		return migrationArtifact{}, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return migrationArtifact{}, errStateChanged
	}
	hash := sha256.New()
	count, err := io.Copy(hash, io.LimitReader(f, (32<<20)+1))
	if err != nil || count != info.Size() {
		return migrationArtifact{}, errStateChanged
	}
	row := migrationArtifact{Name: name, Bytes: count}
	copy(row.SHA256[:], hash.Sum(nil))
	return row, nil
}

func migrationManifestCLI(args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf("use migration-manifest export|preview BUNDLE_DIR")
	}
	dir := args[1]
	manifestPath := filepath.Join(dir, "manifest.json")
	switch args[0] {
	case "export":
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		root, err := appConfigPath(".")
		if err != nil {
			return err
		}
		steps := []func(string) error{
			exportCatalog, func(p string) error { return exportState(p, true) },
			func(p string) error { return transferCalibration(p, nil, io.Discard) },
			func(p string) error { return exportListeningEditions(root, p, io.Discard) }, exportOPML,
		}
		manifest := migrationManifest{Version: 1}
		for i, name := range migrationFiles {
			if err := steps[i](filepath.Join(dir, name)); err != nil {
				return fmt.Errorf("%s export failed; use a new bundle after correcting the issue: %w", name, err)
			}
			entry, err := snapshotMigrationFile(dir, name)
			if err != nil {
				return err
			}
			manifest.Files = append(manifest.Files, entry)
		}
		f, err := stateFile(manifestPath)
		if err != nil {
			return err
		}
		if err := finishStateExport(f, json.NewEncoder(f).Encode(manifest)); err != nil {
			return err
		}
		fmt.Fprintln(out, "Migration manifest saved for catalog, state, calibration, editions, and subscriptions.")
	case "preview":
		manifest, err := readOfflineAuditFile[migrationManifest](manifestPath, 64<<10)
		if err != nil {
			return err
		}
		if manifest.Version != 1 || len(manifest.Files) != len(migrationFiles) {
			return fmt.Errorf("invalid migration manifest")
		}
		for i, name := range migrationFiles {
			row, err := snapshotMigrationFile(dir, name)
			if err != nil {
				return err
			}
			if row != manifest.Files[i] {
				return fmt.Errorf("migration artifact %q changed", name)
			}
			fmt.Fprintf(out, "%s · %d verified bytes\n", row.Name, row.Bytes)
		}
		decline := func() io.Reader { return strings.NewReader("no\n") }
		imports := []func(string) error{
			func(p string) error { return importCatalog(p, decline(), out) },
			func(p string) error { return importState(p, nil, out) },
			func(p string) error { return transferCalibration(p, decline(), out) },
			func(p string) error { return transferListeningEditions(p, decline(), out) },
			func(p string) error { return importOPML(p, decline(), out) },
		}
		for i, name := range migrationFiles {
			fmt.Fprintf(out, "Destination preview · %s\n", name)
			if err := imports[i](filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("choose export or preview")
	}
	fmt.Fprintln(out, "Credentials, raw listening history, and offline audio are managed separately.")
	return nil
}
