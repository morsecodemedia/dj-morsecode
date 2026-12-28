package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type discoveryCopyReview struct{ Left, Right string }

func discoveryCopyReviewPath() (string, error) {
	root, err := os.UserConfigDir()
	return filepath.Join(root, "dj-morsecode", "discovery-copy-reviews.json"), err
}

func reviewFalseRecordingCopy(a, b source.MediaItem) error {
	left, right := copySourceKey(a), copySourceKey(b)
	if !a.Valid() || !b.Valid() || left == right {
		return fmt.Errorf("choose copies from two distinct identified sources")
	}
	if left > right {
		left, right = right, left
	}
	path, err := discoveryCopyReviewPath()
	if err != nil {
		return err
	}
	return withFileLock(path+".lock", func() error {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		var reviews []discoveryCopyReview
		if len(data) > 0 {
			if err := json.Unmarshal(data, &reviews); err != nil {
				return err
			}
		}
		if !slices.Contains(reviews, discoveryCopyReview{left, right}) {
			reviews = append(reviews, discoveryCopyReview{left, right})
		}
		return saveStateJSON(path, reviews)
	})
}

func reviewedRecordingCopyPairs() (map[recordingCopyPair]bool, error) {
	path, err := discoveryCopyReviewPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[recordingCopyPair]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	var reviews []discoveryCopyReview
	if err := json.Unmarshal(data, &reviews); err != nil {
		return nil, err
	}
	denied := make(map[recordingCopyPair]bool, len(reviews))
	for _, review := range reviews {
		left, right := strings.ToLower(strings.TrimSpace(review.Left)), strings.ToLower(strings.TrimSpace(review.Right))
		if left != "" && right != "" && left != right {
			denied[recordingCopyPair{left, right}] = true
		}
	}
	return denied, nil
}
