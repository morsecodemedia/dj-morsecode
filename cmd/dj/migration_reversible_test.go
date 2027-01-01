package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestReversibleMigrationRefusesLaterEditsAndRestoresOriginalFiles(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "receipt.json")
	receipt := reversibleMigration{
		Before: map[string][]byte{"stations.json": []byte("[]")},
		After:  map[string][]byte{"stations.json": []byte("[{}]"), "podcasts.json": []byte("[]")},
	}
	if err := installReversibleFiles(root, receipt.After); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, receipt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "podcasts.json"), []byte("[{}]"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := rollbackReversibleMigration(root, path, receipt, strings.NewReader("yes\n"), &out); !errors.Is(err, errStateChanged) {
		t.Fatalf("later edit was not protected: %v", err)
	}
	if err := installReversibleFiles(root, receipt.After); err != nil {
		t.Fatal(err)
	}
	if err := rollbackReversibleMigration(root, path, receipt, strings.NewReader("no\n"), &out); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "stations.json")); string(data) != "[{}]" {
		t.Fatal("declined rollback changed catalog")
	}
	if err := rollbackReversibleMigration(root, path, receipt, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "stations.json")); string(data) != "[]" {
		t.Fatal("original catalog not restored")
	}
	for _, name := range []string{"podcasts.json", "receipt.json"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", name, err)
		}
	}
}

func TestReversibleMigrationQueueLockRejectsLiveOwner(t *testing.T) {
	root := t.TempDir()
	ownerPath := filepath.Join(root, migrationQueueOwnerFile)
	owner := queueOwner{ID: "player", Updated: time.Now()}
	if err := saveStateJSON(ownerPath, owner); err != nil {
		t.Fatal(err)
	}
	names := []string{migrationQueueFile}
	called := false
	update := func() error {
		called = true
		return nil
	}
	if err := withReversibleMigrationLocks(root, names, update); err == nil || called {
		t.Fatalf("active queue owner was ignored: called %v, %v", called, err)
	}
	owner.Updated = time.Now().Add(-queueOwnerTimeout)
	if err := saveStateJSON(ownerPath, owner); err != nil {
		t.Fatal(err)
	}
	if err := withReversibleMigrationLocks(root, names, update); err != nil || !called {
		t.Fatalf("stale owner prevented a reviewed update: called %v, %v", called, err)
	}
}

func TestReversibleMigrationProtectsRecreatedStationMark(t *testing.T) {
	root := t.TempDir()
	name := "favorites/fixture"
	path := filepath.Join(root, name)
	receipt := reversibleMigration{After: map[string][]byte{name: {}}}
	if err := installReversibleFiles(root, receipt.After); err != nil {
		t.Fatal(err)
	}
	identity, err := identifyMigrationFile(path)
	if err != nil {
		t.Fatal(err)
	}
	receipt.Installed = map[string]migrationFileIdentity{name: identity}
	if err := os.Rename(path, filepath.Join(root, "previous-marker")); err != nil {
		t.Fatal(err)
	}
	if err := writeReversibleFile(path, []byte{}); err != nil {
		t.Fatal(err)
	}
	err = rollbackReversibleMigration(root, filepath.Join(root, "receipt.json"), receipt, strings.NewReader("yes\n"), &bytes.Buffer{})
	if !errors.Is(err, errStateChanged) {
		t.Fatalf("later replacement of an empty marker was accepted: %v", err)
	}
}

func TestReversibleMigrationProfileLockIsExclusive(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "darwin" {
		t.Setenv("HOME", dir)
	} else {
		t.Setenv("XDG_CONFIG_HOME", dir)
	}
	shared, err := lockProfileSession(false)
	if err != nil {
		t.Fatal(err)
	}
	if unlocked, err := lockProfileSession(true); err == nil {
		unlocked()
		shared()
		t.Fatal("migration opened an occupied profile")
	}
	shared()
	exclusive, err := lockProfileSession(true)
	if err != nil {
		t.Fatal(err)
	}
	defer exclusive()
	if unlocked, err := lockProfileSession(false); err == nil {
		unlocked()
		t.Fatal("a session opened during a migration")
	}
}

func TestInterruptedReversibleMigrationRollsBackExactPartialWrites(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "receipt.json")
	receipt := reversibleMigration{RollbackStarted: true,
		Before: map[string][]byte{"stations.json": []byte("[]")},
		After:  map[string][]byte{"stations.json": []byte("[{}]"), "podcasts.json": []byte("[]")},
	}
	if err := installReversibleFiles(root, map[string][]byte{"stations.json": receipt.After["stations.json"]}); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path, receipt); err != nil {
		t.Fatal(err)
	}
	if err := rollbackReversibleMigration(root, path, receipt, strings.NewReader("yes\n"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "stations.json")); string(data) != "[]" {
		t.Fatal("partial write was not restored")
	}
	if _, err := os.Stat(filepath.Join(root, "podcasts.json")); !os.IsNotExist(err) {
		t.Fatalf("unapplied path changed: %v", err)
	}
}
