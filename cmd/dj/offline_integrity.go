package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const offlineIntegritySuffix = ".integrity.json"

type offlineIntegrity struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func inspectOfflineFile(path string) (offlineIntegrity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return offlineIntegrity{}, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > episodeDownloadLimit {
		return offlineIntegrity{}, errors.New("invalid offline audio file")
	}
	file, err := os.Open(path)
	if err != nil {
		return offlineIntegrity{}, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return offlineIntegrity{}, err
	}
	if !os.SameFile(info, opened) {
		return offlineIntegrity{}, errors.New("offline audio changed before verification")
	}
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, episodeDownloadLimit+1))
	if err != nil {
		return offlineIntegrity{}, err
	}
	after, err := file.Stat()
	if err != nil {
		return offlineIntegrity{}, err
	}
	if size != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return offlineIntegrity{}, errors.New("offline audio changed during verification")
	}
	return offlineIntegrity{Size: size, SHA256: hex.EncodeToString(digest.Sum(nil))}, nil
}

func verifyOfflineDownloads(out io.Writer) error {
	items, err := downloadedEpisodes()
	if err != nil {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "No offline downloads to verify.")
		return nil
	}
	dir, err := podcastDownloadDir()
	if err != nil {
		return err
	}
	issues := 0
	for _, item := range items {
		path, err := podcastDownloadPath(item)
		if err != nil {
			return err
		}
		result := "verified"
		err = withFileLock(filepath.Join(dir, ".budget-lock"), func() error {
			expected, err := readOptionalJSON[offlineIntegrity](path + offlineIntegritySuffix)
			if err != nil {
				return err
			}
			if expected == (offlineIntegrity{}) {
				result = "no recorded checksum"
				return nil
			}
			actual, err := inspectOfflineFile(path)
			if err != nil {
				return err
			}
			if expected != actual {
				return errors.New("checksum or size mismatch")
			}
			return nil
		})
		if err != nil {
			issues++
			result = err.Error()
		}
		fmt.Fprintf(out, "%q · %s\n", item.Title, result)
	}
	if issues > 0 {
		return fmt.Errorf("%d offline downloads failed verification", issues)
	}
	return nil
}
