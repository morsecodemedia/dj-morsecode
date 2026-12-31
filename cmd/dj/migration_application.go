package main

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"golang.org/x/sys/unix"
)

type migrationReceipt struct {
	Version                             int
	Bundle, Destination                 string
	DestinationDevice, DestinationInode uint64
	Manifest                            migrationManifest
	Next                                int
	InProgress                          bool
}

func runMigrationApplication(mode, bundle, root string, input io.Reader, out io.Writer, imports []migrationImport) error {
	bundle, err := filepath.Abs(bundle)
	if err != nil {
		return err
	}
	bundle, err = filepath.EvalSymlinks(bundle)
	if err != nil {
		return err
	}
	root, err = filepath.Abs(root)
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
	var stat unix.Stat_t
	if err := unix.Stat(root, &stat); err != nil {
		return err
	}
	receiptPath := filepath.Join(root, "migrations", fmt.Sprintf("%x.json", sha256.Sum256([]byte(bundle))))
	// Serialize migration sessions for this destination, including sessions
	// for distinct bundles. Component importers retain their own review locks.
	return withStateLock(filepath.Join(root, "migrations", "apply"), func() error {
		manifest, err := readMigrationManifest(bundle)
		if err != nil {
			return err
		}
		identity := migrationReceipt{
			Version: 1, Bundle: bundle, Destination: root, Manifest: manifest,
			DestinationDevice: uint64(stat.Dev), DestinationInode: stat.Ino,
		}
		receipt, err := readOfflineAuditFile[migrationReceipt](receiptPath, 64<<10)
		switch {
		case errors.Is(err, os.ErrNotExist) && mode == "apply":
			receipt = identity
		case errors.Is(err, os.ErrNotExist):
			return fmt.Errorf("no migration receipt for this bundle and destination")
		case err != nil:
			return err
		default:
			savedIdentity := receipt
			savedIdentity.Next, savedIdentity.InProgress = 0, false
			if !reflect.DeepEqual(savedIdentity, identity) || receipt.Next < 0 ||
				receipt.Next > len(migrationFiles) || receipt.InProgress && receipt.Next == len(migrationFiles) {
				return fmt.Errorf("migration receipt does not match this bundle and destination")
			}
			if mode == "apply" {
				return fmt.Errorf("migration receipt already exists; use migration-manifest resume")
			}
		}
		staged, err := stageMigrationFiles(bundle, manifest)
		if err != nil {
			return err
		}
		defer os.RemoveAll(staged)
		if receipt.InProgress {
			fmt.Fprintf(out, "Re-review %s after an interrupted import. Its prior changes may already be present.\n", migrationFiles[receipt.Next])
		}
		if err := saveStateJSON(receiptPath, receipt); err != nil {
			return err
		}
		scanner := bufio.NewScanner(input)
		for i := receipt.Next; i < len(migrationFiles); i++ {
			name := migrationFiles[i]
			fmt.Fprintf(out, "Destination review · %s\n", name)
			answer := migrationApproval{input: scanner, mark: func() error {
				receipt.InProgress = true
				return saveStateJSON(receiptPath, receipt)
			}}
			if err := imports[i](filepath.Join(staged, name), &answer, out); err != nil {
				return fmt.Errorf("%s import paused; use migration-manifest resume: %w", name, err)
			}
			if answer.asked && !answer.approved {
				_, err := fmt.Fprintln(out, "Migration paused. Run migration-manifest resume with the same bundle to continue.")
				return err
			}
			receipt.Next, receipt.InProgress = i+1, false
			if err := saveStateJSON(receiptPath, receipt); err != nil {
				return err
			}
		}
		_, err = fmt.Fprintln(out, "Migration complete. Credentials, raw listening history, and offline audio are managed separately.")
		return err
	})
}

func stageMigrationFiles(bundle string, manifest migrationManifest) (string, error) {
	dir, err := os.MkdirTemp("", "dj-migration-*")
	if err != nil {
		return "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(dir)
		}
	}()
	for i, name := range migrationFiles {
		file, err := stateFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		row, err := copyMigrationFile(bundle, name, file)
		if err := errors.Join(err, file.Close()); err != nil {
			return "", err
		}
		if row != manifest.Files[i] {
			return "", fmt.Errorf("migration artifact %q changed", name)
		}
	}
	cleanup = false
	return dir, nil
}

// Each component calls confirmTransfer at most once. Sharing this scanner stops
// a component's confirmation scanner from reading ahead into the next answer.
type migrationApproval struct {
	input           *bufio.Scanner
	mark            func() error
	asked, approved bool
	answer          *strings.Reader
}

func (approval *migrationApproval) Read(p []byte) (int, error) {
	if approval.asked {
		if approval.answer == nil {
			return 0, io.EOF
		}
		return approval.answer.Read(p)
	}
	approval.asked = true
	if !approval.input.Scan() {
		if err := approval.input.Err(); err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	line := approval.input.Text()
	if strings.EqualFold(strings.TrimSpace(line), "yes") {
		if err := approval.mark(); err != nil {
			return 0, err
		}
		approval.approved = true
	}
	approval.answer = strings.NewReader(line + "\n")
	return approval.answer.Read(p)
}
