package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type offlineAuditEntry struct {
	ID                                                   string
	Complete, Protected, Resumable, Transcript, Chapters bool
	AudioBytes, PartialBytes                             int64
	Issues                                               []string `json:",omitempty"`
}

type offlineAuditReport struct {
	BudgetBytes, UsedBytes int64
	Episodes               []offlineAuditEntry
}

func readOfflineAuditFile[T any](path string, limit int64) (T, error) {
	var value T
	file, err := os.Open(path)
	if err != nil {
		return value, err
	}
	defer file.Close()
	data, err := remote.ReadLimit(file, limit)
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(data, &value)
	return value, err
}

func scanOfflineDownloads(dir string) (offlineAuditReport, error) {
	report := offlineAuditReport{BudgetBytes: podcastBudget(), Episodes: []offlineAuditEntry{}}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return report, nil
	}
	if err != nil {
		return report, err
	}
	type files struct{ audio, partial, manifest, marker, sidecar, keep os.DirEntry }
	bundles := make(map[string]files)
	for _, entry := range entries {
		id, suffix, ok := strings.Cut(entry.Name(), ".audio")
		if !ok || id == "" || !entry.Type().IsRegular() {
			continue
		}
		set := bundles[id]
		switch suffix {
		case "":
			set.audio = entry
		case ".partial":
			set.partial = entry
		case ".json":
			set.manifest = entry
		case ".partial.json":
			set.marker = entry
		case ".publisher.json":
			set.sidecar = entry
		case ".keep":
			set.keep = entry
		default:
			continue
		}
		bundles[id] = set
	}
	ids := make([]string, 0, len(bundles))
	for id := range bundles {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		set := bundles[id]
		row := offlineAuditEntry{ID: id, Protected: set.keep != nil}
		size := func(file os.DirEntry) (int64, error) {
			if file == nil {
				return 0, nil
			}
			info, err := file.Info()
			if err != nil {
				return 0, err
			}
			return info.Size(), nil
		}
		row.AudioBytes, err = size(set.audio)
		if err != nil {
			return report, err
		}
		row.PartialBytes, err = size(set.partial)
		if err != nil {
			return report, err
		}
		publisherSize, err := size(set.sidecar)
		if err != nil {
			return report, err
		}
		report.UsedBytes += row.AudioBytes + row.PartialBytes + publisherSize
		switch {
		case set.manifest != nil:
			item, err := readOfflineAuditFile[source.MediaItem](filepath.Join(dir, set.manifest.Name()), 64<<10)
			address, keyErr := podcastDownloadPath(item)
			if err != nil || keyErr != nil || filepath.Base(address) != id+".audio" {
				row.Issues = append(row.Issues, "episode manifest is invalid or mismatched")
			} else if row.AudioBytes == 0 {
				row.Issues = append(row.Issues, "episode manifest has no audio")
			} else {
				row.Complete = true
			}
		case set.audio != nil:
			row.Issues = append(row.Issues, "audio has no episode manifest")
		}
		if set.marker != nil && set.partial != nil {
			marker, err := readOfflineAuditFile[downloadResume](filepath.Join(dir, set.marker.Name()), 16<<10)
			_, urlErr := remote.URL(marker.URL, nil)
			row.Resumable = err == nil && urlErr == nil && row.PartialBytes > 0 && strongDownloadETag(marker.ETag)
		}
		if set.partial != nil && !row.Resumable {
			row.Issues = append(row.Issues, "partial audio has no reusable publisher validator")
		}
		if set.marker != nil && set.partial == nil {
			row.Issues = append(row.Issues, "resume marker has no partial audio")
		}
		if set.sidecar != nil {
			sidecar, err := readOfflineAuditFile[offlineEpisodeMetadata](filepath.Join(dir, set.sidecar.Name()), offlineMetadataLimit)
			if err != nil {
				row.Issues = append(row.Issues, "publisher metadata is unreadable")
			} else {
				row.Transcript, row.Chapters = len(sidecar.Transcript.Cues) > 0, len(sidecar.Chapters) > 0
			}
		}
		if set.audio == nil && (set.keep != nil || set.sidecar != nil) {
			row.Issues = append(row.Issues, "saved publisher metadata or protection marker has no audio")
		}
		report.Episodes = append(report.Episodes, row)
	}
	return report, nil
}

func auditOfflineDownloads(structured bool, out io.Writer) error {
	dir, err := podcastDownloadDir()
	if err != nil {
		return err
	}
	report, err := scanOfflineDownloads(dir)
	if err != nil {
		return err
	}
	if structured {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	complete, resumable, issues := 0, 0, 0
	for _, entry := range report.Episodes {
		if entry.Complete {
			complete++
		}
		if entry.Resumable {
			resumable++
		}
		for _, issue := range entry.Issues {
			fmt.Fprintf(out, "%s · %s\n", entry.ID, issue)
			issues++
		}
	}
	_, err = fmt.Fprintf(out, "%d complete · %d resumable partials · %d issues · %d/%d bytes used\n", complete, resumable, issues, report.UsedBytes, report.BudgetBytes)
	return err
}
