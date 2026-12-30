package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var auditLRCOffset = regexp.MustCompile(`(?i)^\s*\[offset:([^\]]*)\]\s*$`)

func auditLyricFolders(roots []string, out io.Writer) error {
	if len(roots) == 0 {
		roots = filepath.SplitList(os.Getenv("DJ_MORSECODE_LYRIC_FOLDERS"))
	}
	scopes := make(map[string]string)
	localDurations := make(map[string]time.Duration)
	for _, cached := range loadLocalIndex(localIndexPath()) {
		path := cached.Item.Ref.URI
		if path != "" && cached.Item.Duration > 0 {
			localDurations[strings.TrimSuffix(path, filepath.Ext(path))] = cached.Item.Duration
		}
	}
	count := 0
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".lrc") {
				continue
			}
			count++
			path := filepath.Join(root, entry.Name())
			draft, err := readLyricDraft(path)
			if err != nil {
				fmt.Fprintf(out, "%q · unreadable LRC\n", path)
				continue
			}
			song := draft.Song()
			scope := strings.ToLower(entry.Name())
			if !recordingIDPattern.MatchString(strings.TrimSuffix(scope, ".lrc")) {
				scope += "\x00" + strings.ToLower(strings.TrimSpace(song.Album)) + "\x00" + song.Duration.String()
			}
			if previous := scopes[scope]; previous != "" {
				fmt.Fprintf(out, "%q · scope duplicates %q · review preferred copy\n", path, previous)
			} else {
				scopes[scope] = path
			}
			for i, line := range strings.Split(draft.Content, "\n") {
				if match := auditLRCOffset.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
					ms, e := strconv.ParseInt(strings.TrimSpace(match[1]), 10, 64)
					if e != nil || ms < -maxRadioLyricOffsetMS || ms > maxRadioLyricOffsetMS {
						fmt.Fprintf(out, "%q · line %d invalid offset · review removing or replacing this tag\n", path, i+1)
					}
				}
			}
			duration := song.Duration
			reference := "declared duration"
			if stem, err := filepath.EvalSymlinks(path); err == nil {
				if actual := localDurations[strings.TrimSuffix(stem, filepath.Ext(stem))]; actual > 0 {
					duration, reference = actual, "indexed track duration"
				}
			}
			if duration > 0 {
				for _, cue := range song.Timeline {
					if cue.Time > duration {
						fmt.Fprintf(out, "%q · cue %s exceeds %s %s · review its timestamp\n", path, cue.Time, reference, duration)
					}
				}
			}
		}
	}
	_, err := fmt.Fprintf(out, "Audited %d local lyric files.\n", count)
	return err
}
