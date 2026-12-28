package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// savedMomentCollection groups references to existing saved moments by stable file ID.
type savedMomentCollection struct {
	Name    string   `json:"name"`
	Moments []string `json:"moments"`
}

func (c savedMomentCollection) filename() string {
	return fmt.Sprintf("%x.json", sha256.Sum256([]byte(strings.ToLower(c.Name))))
}

func savedMomentCollectionsDir() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "dj-morsecode", "saved-moment-collections"), err
}

func readSavedMomentCollections(dir string) ([]savedMomentCollection, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []savedMomentCollection
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var c savedMomentCollection
		if err := json.Unmarshal(data, &c); err != nil || !validQueueName(c.Name) || c.filename() != entry.Name() || len(c.Moments) == 0 {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// saveSavedMomentCollection accepts only IDs belonging to currently saved moments.
func saveSavedMomentCollection(dir string, collection savedMomentCollection, available []mediaBookmark) error {
	if !validQueueName(collection.Name) || len(collection.Moments) == 0 {
		return fmt.Errorf("invalid saved moment collection")
	}
	allowed := make(map[string]bool, len(available))
	for _, moment := range available {
		allowed[savedMomentCollectionID(moment)] = true
	}
	seen := make(map[string]bool, len(collection.Moments))
	for _, id := range collection.Moments {
		if id == "" || filepath.Base(id) != id || !allowed[id] || seen[id] {
			return fmt.Errorf("collection must reference distinct existing saved moments")
		}
		seen[id] = true
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return saveStateJSON(filepath.Join(dir, collection.filename()), collection)
}

func savedMomentCollectionID(moment mediaBookmark) string {
	return fmt.Sprintf("%x.json", sha256.Sum256([]byte(mediaBookmarkItemKey(moment.Item)+"\x00"+moment.File)))
}

func manageSavedMomentCollections(args []string, out io.Writer) error {
	root, err := mediaBookmarksRoot()
	if err != nil {
		return err
	}
	_, feeds, _ := openEpisodeCache()
	model := model{EpisodeCache: feeds, ObservationHistory: observation.OpenUserListeningSink()}
	moments, err := readSavedMoments(root, model.legacyMomentItems())
	if err != nil {
		return err
	}
	dir, err := savedMomentCollectionsDir()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "moments":
		for _, moment := range moments {
			fmt.Fprintf(out, "%s · %q · %q\n", savedMomentCollectionID(moment), moment.Name, moment.Item.Title)
		}
	case len(args) == 1 && args[0] == "list":
		collections, err := readSavedMomentCollections(dir)
		if err != nil {
			return err
		}
		for _, collection := range collections {
			fmt.Fprintf(out, "%q · %d moments\n", collection.Name, len(collection.Moments))
		}
	case len(args) == 2 && args[0] == "show":
		collections, err := readSavedMomentCollections(dir)
		if err != nil {
			return err
		}
		index := slices.IndexFunc(collections, func(c savedMomentCollection) bool { return strings.EqualFold(c.Name, args[1]) })
		if index < 0 {
			return fmt.Errorf("saved moment collection %q was not found", args[1])
		}
		for _, id := range collections[index].Moments {
			index := slices.IndexFunc(moments, func(m mediaBookmark) bool { return savedMomentCollectionID(m) == id })
			if index < 0 {
				fmt.Fprintf(out, "%s · unavailable\n", id)
			} else {
				moment := moments[index]
				fmt.Fprintf(out, "%s · %q · %q · %s\n", id, moment.Name, moment.Item.Title, moment.Position)
			}
		}
	case len(args) >= 3 && args[0] == "save":
		return saveSavedMomentCollection(dir, savedMomentCollection{Name: args[1], Moments: args[2:]}, moments)
	default:
		return fmt.Errorf("use moment-collection list, moments, show NAME, or save NAME MOMENT_ID...")
	}
	return nil
}
