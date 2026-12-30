package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type audiobookBookPlan struct {
	Old, New string
	Digest   string
}

func bookMigrationChanges(oldID, newID string, out io.Writer) (map[string][]byte, map[string][]byte, error) {
	if err := rehearseAudiobookMigration(oldID, newID, out); err != nil {
		return nil, nil, err
	}
	before, after, err := reviewedAudiobookMapping(oldID, newID)
	if err != nil {
		return nil, nil, err
	}
	progress, positions, err := openMediaProgress()
	if err != nil {
		return nil, nil, err
	}
	if positions == nil {
		positions = make(map[string]time.Duration)
	}
	bookPath, err := bookProgressPath()
	if err != nil {
		return nil, nil, err
	}
	books, err := readAudiobookPartProgress(bookPath)
	if err != nil {
		return nil, nil, err
	}
	if len(books[after.Key].Completed) > 0 || books[after.Key].Checkpoint != "" {
		return nil, nil, fmt.Errorf("replacement already has book-level progress")
	}
	source := books[before.Key]
	next := audiobookPartProgress{Completed: make(map[string]time.Time)}
	oldData, newData := make(map[string][]byte), make(map[string][]byte)
	stage := func(path string, value any, empty bool) error {
		raw, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil {
			if empty {
				return fmt.Errorf("replacement moment already exists")
			}
			oldData[path] = raw
		}
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		newData[path] = data
		return nil
	}
	for i, old := range before.Items {
		target := after.Items[i]
		if old.Ref.ID == source.Checkpoint {
			next.Checkpoint = target.Ref.ID
		}
		if at, ok := source.Completed[old.Ref.ID]; ok {
			next.Completed[target.Ref.ID] = at
		}
		oldKey, newKey := progressKey(old), progressKey(target)
		at := positions[oldKey]
		if existing := positions[newKey]; existing != 0 && existing != at {
			return nil, nil, fmt.Errorf("replacement part has an incompatible resume position")
		}
		if at > 0 {
			positions[newKey] = at
		}
		from, err := mediaBookmarksDir(old)
		if err != nil {
			return nil, nil, err
		}
		to, err := mediaBookmarksDir(target)
		if err != nil {
			return nil, nil, err
		}
		marks, err := readMediaBookmarks(from)
		if err != nil {
			return nil, nil, err
		}
		for _, mark := range marks {
			name := fmt.Sprintf("book-migration-%x.json", sha256.Sum256([]byte(oldKey+"\x00"+mark.File)))
			mark.Item = target
			if err := stage(filepath.Join(to, name), mark, true); err != nil {
				return nil, nil, err
			}
		}
	}
	if source.Checkpoint != "" && next.Checkpoint == "" || len(source.Completed) != len(next.Completed) {
		return nil, nil, fmt.Errorf("some book progress refers to parts absent from the mapping")
	}
	books[after.Key] = next
	if err := stage(progress, positions, false); err != nil {
		return nil, nil, err
	}
	if err := stage(bookPath, books, false); err != nil {
		return nil, nil, err
	}
	return oldData, newData, nil
}

func bookMigrationDigest(old, next map[string][]byte) string {
	data, _ := json.Marshal([]map[string][]byte{old, next})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func saveAudiobookBookPlan(old, next, file string, out io.Writer) error {
	base, changes, err := bookMigrationChanges(old, next, out)
	if err != nil {
		return err
	}
	handle, err := stateFile(file)
	if err != nil {
		return err
	}
	return finishStateExport(handle, json.NewEncoder(handle).Encode(audiobookBookPlan{old, next, bookMigrationDigest(base, changes)}))
}

func applyAudiobookBookPlan(file string, in io.Reader, out io.Writer) error {
	plan, err := readOfflineAuditFile[audiobookBookPlan](file, 64<<10)
	if err != nil {
		return err
	}
	old, next, err := bookMigrationChanges(plan.Old, plan.New, out)
	if err != nil {
		return err
	}
	if plan.Digest != bookMigrationDigest(old, next) {
		return errStateChanged
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	paths := slices.Sorted(maps.Keys(next))
	return withRecoveryLocks("", paths, func() error {
		base, latest, err := bookMigrationChanges(plan.Old, plan.New, io.Discard)
		if err != nil {
			return err
		}
		if bookMigrationDigest(base, latest) != plan.Digest {
			return errStateChanged
		}
		return applyRecoveryFiles("", paths, base, latest, restoreRecoveryBytes)
	})
}
