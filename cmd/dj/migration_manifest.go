package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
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
	return copyMigrationFile(dir, name, io.Discard)
}

func copyMigrationFile(dir, name string, destination io.Writer) (migrationArtifact, error) {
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
	count, err := io.Copy(io.MultiWriter(hash, destination), io.LimitReader(f, (32<<20)+1))
	if err != nil || count != info.Size() {
		return migrationArtifact{}, errStateChanged
	}
	row := migrationArtifact{Name: name, Bytes: count}
	copy(row.SHA256[:], hash.Sum(nil))
	return row, nil
}

func migrationManifestCLI(args []string, out io.Writer) error {
	if len(args) != 2 {
		return fmt.Errorf("use migration-manifest export|preview|apply|resume|apply-reversible|rollback BUNDLE_DIR")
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
	case "apply-reversible", "rollback":
		return reversibleMigrationCLI(args[0], dir, os.Stdin, out)
	case "apply", "resume", "_review-reversible":
		root, err := appConfigPath(".")
		if err != nil {
			return err
		}
		mode := args[0]
		imports := migrationImports()
		if mode == "_review-reversible" {
			if os.Getenv(reversibleMigrationStageEnv) != root {
				return fmt.Errorf("reversible review requires a temporary profile prepared by apply-reversible")
			}
			mode = "apply"
			imports[1] = func(_ string, in io.Reader, out io.Writer) error {
				return reviewReversiblePortableState(root, in, out)
			}
		}
		return runMigrationApplication(mode, dir, root, os.Stdin, out, imports)
	case "preview":
		manifest, err := readMigrationManifest(dir)
		if err != nil {
			return err
		}
		staged, err := stageMigrationFiles(dir, manifest)
		if err != nil {
			return err
		}
		defer os.RemoveAll(staged)
		for _, row := range manifest.Files {
			fmt.Fprintf(out, "%s · %d verified bytes\n", row.Name, row.Bytes)
		}
		imports := migrationImports()
		for i, name := range migrationFiles {
			fmt.Fprintf(out, "Destination preview · %s\n", name)
			if err := imports[i](filepath.Join(staged, name), strings.NewReader("no\n"), out); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("choose export, preview, apply, resume, apply-reversible, or rollback")
	}
	fmt.Fprintln(out, "Credentials, raw listening history, and offline audio are managed separately.")
	return nil
}

func readMigrationManifest(dir string) (migrationManifest, error) {
	manifest, err := readOfflineAuditFile[migrationManifest](filepath.Join(dir, "manifest.json"), 64<<10)
	if err != nil {
		return migrationManifest{}, err
	}
	if manifest.Version != 1 || len(manifest.Files) != len(migrationFiles) {
		return migrationManifest{}, fmt.Errorf("invalid migration manifest")
	}
	for i, name := range migrationFiles {
		if manifest.Files[i].Name != name {
			return migrationManifest{}, fmt.Errorf("invalid migration artifact name")
		}
	}
	return manifest, nil
}

type migrationImport func(string, io.Reader, io.Writer) error

func migrationImports() []migrationImport {
	return []migrationImport{
		importCatalog,
		func(path string, input io.Reader, out io.Writer) error { return importState(path, input, out) },
		func(path string, input io.Reader, out io.Writer) error {
			err := transferCalibration(path, input, out)
			if errors.Is(err, errNoCalibrationMatches) {
				_, err = fmt.Fprintln(out, "No calibration changes matched the destination.")
			}
			return err
		},
		transferListeningEditions,
		importOPML,
	}
}
