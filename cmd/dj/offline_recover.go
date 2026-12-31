package main

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func recoverOfflineDownload(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 && len(args) != 3 {
		return fmt.Errorf("use offline-recover ID [--apply EXPECTED_SHA256]")
	}
	id := args[0]
	path, err := offlineJobPath(id)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	report, err := scanOfflineDownloads(dir)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(report.Episodes, func(row offlineAuditEntry) bool { return row.ID == id })
	if index < 0 {
		return fmt.Errorf("download not found in offline-audit")
	}
	row := report.Episodes[index]
	fmt.Fprintf(out, "%s · %d audio bytes · %d partial bytes · protected %t\n", id, row.AudioBytes, row.PartialBytes, row.Protected)
	for _, issue := range row.Issues {
		fmt.Fprintln(out, issue)
	}
	if row.Complete {
		fmt.Fprintln(out, "The audio already has a valid episode manifest.")
		return nil
	}
	item, err := identifyOfflineRecovery(path)
	if err != nil {
		return err
	}
	integrity, err := readOptionalJSON[offlineIntegrity](path + offlineIntegritySuffix)
	if err != nil {
		return err
	}
	target := path
	if row.AudioBytes == 0 {
		target = path + ".partial"
	}
	digest, err := inspectOfflineFile(target)
	if err != nil {
		return fmt.Errorf("no completed candidate audio is available")
	}
	if integrity != (offlineIntegrity{}) && integrity != digest {
		return fmt.Errorf("candidate audio conflicts with the saved episode checksum")
	}
	fmt.Fprintf(out, "Candidate for %q · %d bytes · SHA-256 %s\n", item.Title, digest.Size, digest.SHA256)
	if len(args) == 1 {
		if integrity == (offlineIntegrity{}) {
			fmt.Fprintln(out, "Use a trusted checksum for this exact episode before approving recovery.")
		}
		return nil
	}
	expected := strings.ToLower(args[2])
	checksum, e := hex.DecodeString(expected)
	if args[1] != "--apply" || e != nil || len(checksum) != 32 || expected != digest.SHA256 {
		return fmt.Errorf("expected SHA-256 does not match the candidate audio")
	}
	fmt.Fprintln(out, "Recover this verified audio under its existing episode identity?")
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path+".download", func() error {
		return withFileLock(filepath.Join(dir, ".budget-lock"), func() error {
			latestItem, err := identifyOfflineRecovery(path)
			if err != nil || latestItem.Ref != item.Ref {
				return errStateChanged
			}
			latest, err := inspectOfflineFile(target)
			if err != nil || latest != digest {
				return errStateChanged
			}
			before, err := readOptionalJSON[offlineIntegrity](path + offlineIntegritySuffix)
			if err != nil || before != integrity {
				return errStateChanged
			}
			if target != path {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					return errStateChanged
				}
			}
			if err := saveStateJSON(path+offlineIntegritySuffix, digest); err != nil {
				return err
			}
			if target != path {
				if err := os.Link(target, path); err != nil {
					return err
				}
			}
			if err := saveStateJSON(path+".json", latestItem); err != nil {
				return err
			}
			if target != path {
				_ = os.Remove(target)
				_ = os.Remove(target + ".json")
			}
			_ = os.Remove(path + offlineJobSuffix)
			fmt.Fprintln(out, "Recovered the offline episode.")
			return nil
		})
	})
}

func identifyOfflineRecovery(path string) (source.MediaItem, error) {
	matches := func(item source.MediaItem) bool {
		expected, err := podcastDownloadPath(item)
		return err == nil && expected == path
	}
	item, _ := readOfflineAuditFile[source.MediaItem](path+".json", 64<<10)
	if matches(item) {
		return item, nil
	}
	job, _ := readOfflineAuditFile[offlineJob](path+offlineJobSuffix, 64<<10)
	if matches(job.Item) {
		return job.Item, nil
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return source.MediaItem{}, err
	}
	for _, feed := range feeds {
		if index := slices.IndexFunc(feed.Episodes, matches); index >= 0 {
			return feed.Episodes[index], nil
		}
	}
	return source.MediaItem{}, fmt.Errorf("no local job, manifest, or cached episode matches this download ID")
}
