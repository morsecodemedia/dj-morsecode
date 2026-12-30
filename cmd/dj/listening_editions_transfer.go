package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

var editionStateID = regexp.MustCompile(`^[a-f0-9]{64}\.json$`)

type listeningEditionsBundle struct {
	Version int
	Files   map[string][]byte
}

func validateEditionEntry(name string, data []byte) error {
	if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name || len(data) > offlineMetadataLimit {
		return fmt.Errorf("invalid listening edition file")
	}
	dir, file := filepath.ToSlash(filepath.Dir(name)), filepath.Base(name)
	switch {
	case name == reviewedEditionFile:
		var value reviewedDJEdition
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		if !validQueueName(value.Name) || len(value.Recordings) > 20 {
			return fmt.Errorf("invalid edition")
		}
		for id, facts := range value.Recordings {
			if !recordingIDPattern.MatchString(id) || len(facts) > maxTrackPopups {
				return fmt.Errorf("invalid edition recording")
			}
		}
	case dir == "local-transcripts" && editionStateID.MatchString(file):
		var value podcast.Transcript
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		if len(value.Cues) == 0 {
			return fmt.Errorf("empty transcript")
		}
	case dir == "saved-moment-collections" && editionStateID.MatchString(file):
		var value savedMomentCollection
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		if !validQueueName(value.Name) || value.filename() != file || len(value.Moments) == 0 {
			return fmt.Errorf("invalid collection")
		}
	case strings.HasPrefix(dir, "media-bookmarks/") && editionStateID.MatchString(filepath.Base(dir)+".json") && filepath.Dir(dir) == "media-bookmarks" && filepath.Ext(file) == ".json" && !strings.HasPrefix(file, "."):
		var value mediaBookmark
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		if !value.Item.Valid() || mediaBookmarkItemKey(value.Item) != filepath.Base(dir) || value.Position < 0 || value.End != 0 && value.End <= value.Position {
			return fmt.Errorf("invalid moment reference")
		}
	default:
		return fmt.Errorf("unexpected listening edition path")
	}
	return nil
}

func transferListeningEditions(file string, in io.Reader, out io.Writer) error {
	root, err := appConfigPath(".")
	if err != nil {
		return err
	}
	if in == nil {
		return exportListeningEditions(root, file, out)
	}
	data, err := readOfflineAuditFile[listeningEditionsBundle](file, 16<<20)
	if err != nil {
		return err
	}
	if data.Version != 1 || len(data.Files) > 1000 {
		return fmt.Errorf("invalid listening edition bundle")
	}
	_, feeds, err := openEpisodeCache()
	if err != nil {
		return err
	}
	downloads, err := downloadedEpisodes()
	if err != nil {
		return err
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	local := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
	episodes := make(map[string]bool)
	for _, feed := range feeds {
		for _, episode := range feed.Episodes {
			episodes[mediaBookmarkItemKey(episode)] = true
		}
	}
	for _, episode := range downloads {
		episodes[mediaBookmarkItemKey(episode)] = true
	}
	before := make(map[string][]byte)
	available := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(data.Files)) {
		content := data.Files[name]
		if err := validateEditionEntry(name, content); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if strings.HasPrefix(name, "media-bookmarks/") {
			var mark mediaBookmark
			_ = json.Unmarshal(content, &mark)
			mark.File = filepath.Base(name)
			available[savedMomentCollectionID(mark)] = true
			if mark.Item.Ref.Source.Kind == source.KindLocal {
				if _, err := local.localPlaybackPath(mark.Item); err != nil {
					fmt.Fprintf(out, "Moment %q needs a local library reference\n", mark.Name)
				}
			} else if !episodes[mediaBookmarkItemKey(mark.Item)] {
				fmt.Fprintf(out, "Moment %q refers to an episode absent from the inbox and downloads\n", mark.Name)
			}
		}
		if strings.HasPrefix(name, "local-transcripts/") && !episodes[strings.TrimSuffix(filepath.Base(name), ".json")] {
			fmt.Fprintln(out, "Imported transcript needs its episode to return to the local cache.")
		}
		current, err := os.ReadFile(filepath.Join(root, name))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil {
			before[name] = current
		}
	}
	for name, content := range data.Files {
		if !strings.HasPrefix(name, "saved-moment-collections/") {
			continue
		}
		var group savedMomentCollection
		_ = json.Unmarshal(content, &group)
		for _, id := range group.Moments {
			if !available[id] {
				return fmt.Errorf("collection %q is missing a bundled moment", group.Name)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(data.Files)) {
		fmt.Fprintf(out, "Restore %s\n", name)
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok || len(data.Files) == 0 {
		return err
	}
	names := slices.Sorted(maps.Keys(data.Files))
	return withRecoveryLocks(root, names, func() error {
		for _, name := range names {
			current, err := os.ReadFile(filepath.Join(root, name))
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			prior, had := before[name]
			if (err == nil) != had || string(current) != string(prior) {
				return errStateChanged
			}
		}
		return applyRecoveryFiles(root, names, before, data.Files, restoreRecoveryBytes)
	})
}

func exportListeningEditions(root, file string, out io.Writer) error {
	data := listeningEditionsBundle{Version: 1, Files: make(map[string][]byte)}
	total := 0
	add := func(name string) error {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if err := validateEditionEntry(name, raw); err != nil {
			return err
		}
		total += len(raw)
		if total > 10<<20 || len(data.Files) >= 1000 {
			return fmt.Errorf("listening editions exceed export limit")
		}
		data.Files[name] = raw
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, reviewedEditionFile)); err == nil {
		if err := add(reviewedEditionFile); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "local-transcripts"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && editionStateID.MatchString(entry.Name()) {
			if err := add(filepath.Join("local-transcripts", entry.Name())); err != nil {
				return err
			}
		}
	}
	groups, err := readSavedMomentCollections(filepath.Join(root, "saved-moment-collections"))
	if err != nil {
		return err
	}
	moments, err := readSavedMoments(filepath.Join(root, "media-bookmarks"), nil)
	if err != nil {
		return err
	}
	for _, group := range groups {
		for _, id := range group.Moments {
			i := slices.IndexFunc(moments, func(mark mediaBookmark) bool { return savedMomentCollectionID(mark) == id })
			if i < 0 {
				return fmt.Errorf("collection %q has an unavailable moment", group.Name)
			}
			mark := moments[i]
			name := filepath.Join("media-bookmarks", mediaBookmarkItemKey(mark.Item), mark.File)
			if _, ok := data.Files[name]; !ok {
				if err := add(name); err != nil {
					return err
				}
			}
		}
		if err := add(filepath.Join("saved-moment-collections", group.filename())); err != nil {
			return err
		}
	}
	handle, err := stateFile(file)
	if err != nil {
		return err
	}
	if err := finishStateExport(handle, json.NewEncoder(handle).Encode(data)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Exported %d listening edition files.\n", len(data.Files))
	return err
}
