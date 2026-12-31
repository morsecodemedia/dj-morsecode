package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func migrationFixture(t *testing.T) (string, migrationManifest) {
	t.Helper()
	dir := t.TempDir()
	manifest := migrationManifest{Version: 1}
	for _, name := range migrationFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		entry, err := snapshotMigrationFile(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		manifest.Files = append(manifest.Files, entry)
	}
	if err := saveStateJSON(filepath.Join(dir, "manifest.json"), manifest); err != nil {
		t.Fatal(err)
	}
	return dir, manifest
}

func TestMigrationApplicationResumeAfterComponentError(t *testing.T) {
	bundle, _ := migrationFixture(t)
	root := t.TempDir()
	var reviewed []string
	var out bytes.Buffer
	interrupted := errors.New("component interrupted after writing")
	fail := true
	imports := make([]migrationImport, len(migrationFiles))
	for i, name := range migrationFiles {
		imports[i] = func(path string, input io.Reader, out io.Writer) error {
			data, err := os.ReadFile(path)
			if err != nil || string(data) != name || filepath.Dir(path) == bundle {
				t.Fatalf("import should receive its verified private copy: %q, %v", data, err)
			}
			reviewed = append(reviewed, name)
			approved, err := confirmTransfer(input, out)
			if err != nil || !approved {
				return err
			}
			if name == "state.json" && fail {
				return interrupted
			}
			return nil
		}
	}
	if err := runMigrationApplication("apply", bundle, root, strings.NewReader("yes\nyes\n"), &out, imports); !errors.Is(err, interrupted) {
		t.Fatalf("expected interruption, got %v", err)
	}
	if !slices.Equal(reviewed, migrationFiles[:2]) {
		t.Fatalf("reviewed %v", reviewed)
	}
	fail = false
	out.Reset()
	reviewed = nil
	if err := runMigrationApplication("resume", bundle, root, strings.NewReader(strings.Repeat("yes\n", 4)), &out, imports); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reviewed, migrationFiles[1:]) || !strings.Contains(out.String(), "Re-review state.json") ||
		!strings.Contains(out.String(), "Migration complete") {
		t.Fatalf("reviewed %v; output %s", reviewed, out.String())
	}
	reviewed = nil
	if err := runMigrationApplication("resume", bundle, root, strings.NewReader(""), io.Discard, imports); err != nil || len(reviewed) > 0 {
		t.Fatalf("complete receipt must be read-only: reviewed %v, %v", reviewed, err)
	}
}

func TestMigrationApplicationRejectsChangedBundleAndDestination(t *testing.T) {
	bundle, manifest := migrationFixture(t)
	root := t.TempDir()
	reviews := 0
	imports := make([]migrationImport, len(migrationFiles))
	for i := range imports {
		imports[i] = func(_ string, in io.Reader, out io.Writer) error {
			reviews++
			_, err := confirmTransfer(in, out)
			return err
		}
	}
	if err := runMigrationApplication("apply", bundle, root, strings.NewReader("\n"), io.Discard, imports); err != nil || reviews != 1 {
		t.Fatalf("expected one declined review, got %d reviews: %v", reviews, err)
	}
	path := filepath.Join(bundle, migrationFiles[0])
	if err := os.WriteFile(path, []byte("new catalog"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runMigrationApplication("resume", bundle, root, strings.NewReader("yes\n"), io.Discard, imports); err == nil ||
		!strings.Contains(err.Error(), "artifact") || reviews != 1 {
		t.Fatalf("changed artifact accepted: %d reviews, %v", reviews, err)
	}
	artifact, err := snapshotMigrationFile(bundle, migrationFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	manifest.Files[0] = artifact
	if err := saveStateJSON(filepath.Join(bundle, "manifest.json"), manifest); err != nil {
		t.Fatal(err)
	}
	if err := runMigrationApplication("resume", bundle, root, strings.NewReader("yes\n"), io.Discard, imports); err == nil ||
		!strings.Contains(err.Error(), "does not match") || reviews != 1 {
		t.Fatalf("changed manifest accepted: %d reviews, %v", reviews, err)
	}
	if err := runMigrationApplication("resume", bundle, t.TempDir(), strings.NewReader("yes\n"), io.Discard, imports); err == nil ||
		!strings.Contains(err.Error(), "no migration receipt") || reviews != 1 {
		t.Fatalf("different destination accepted: %d reviews, %v", reviews, err)
	}
}
