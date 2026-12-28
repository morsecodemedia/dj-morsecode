package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyRecoveryFilesRollsBackPartialRestore(t *testing.T) {
	root := t.TempDir()
	prior := map[string][]byte{"existing.json": []byte("{}")}
	if err := restoreRecoveryBytes(filepath.Join(root, "existing.json"), prior["existing.json"]); err != nil {
		t.Fatal(err)
	}
	names := []string{"existing.json", "new.json", "blocked.json"}
	snapshot := map[string][]byte{"existing.json": []byte("[]"), "new.json": []byte("{}"), "blocked.json": []byte("{}")}
	blocked := errors.New("fixture disk error")
	err := applyRecoveryFiles(root, names, prior, snapshot, func(path string, bytes []byte) error {
		if filepath.Base(path) == "blocked.json" {
			return blocked
		}
		return restoreRecoveryBytes(path, bytes)
	})
	if !errors.Is(err, blocked) {
		t.Fatalf("restore error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, "existing.json"))
	if err != nil || string(data) != "{}" {
		t.Fatalf("existing file = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, "new.json")); !os.IsNotExist(err) {
		t.Fatalf("new file still exists or could not be checked: %v", err)
	}
}
