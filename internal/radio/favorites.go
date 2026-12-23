package radio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Favorites = StationMarks

type StationMarks struct {
	label string
	dir   string
	ids   map[string]bool
}

func OpenUserFavorites() (*Favorites, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("locate favorites: %w", err)
	}
	return openFavorites(filepath.Join(dir, "dj-morsecode", "favorites"))
}

func openFavorites(dir string) (*Favorites, error) {
	return openStationMarks(dir, "favorite")
}

func OpenUserHiddenStations() (*StationMarks, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return openStationMarks(filepath.Join(dir, "dj-morsecode", "hidden-stations"), "hidden station")
}

func OpenUserReducedStations() (*StationMarks, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return openStationMarks(filepath.Join(dir, "dj-morsecode", "reduced-stations"), "station feedback")
}

func OpenUserPinnedIntents() (*StationMarks, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return openStationMarks(filepath.Join(dir, "dj-morsecode", "pinned-intents"), "pinned vibe or mood")
}

func openStationMarks(dir, label string) (*StationMarks, error) {
	favorites := &StationMarks{label: label, dir: dir, ids: make(map[string]bool)}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return favorites, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s list: %w", label, err)
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			favorites.ids[entry.Name()] = true
		}
	}
	return favorites, nil
}

func (f *StationMarks) Contains(stationID string) bool {
	if f == nil {
		return false
	}
	if f.ids[stationID] {
		return true
	}
	if f.label == "favorite" {
		if station, ok := Find(stationID); ok {
			for _, alias := range station.Aliases {
				if f.ids[alias] {
					return true
				}
			}
		}
	}
	return false
}

func (f *StationMarks) Toggle(stationID string) error {
	if !filepath.IsLocal(stationID) || filepath.Base(stationID) != stationID || stationID == "." {
		return fmt.Errorf("invalid station ID %q", stationID)
	}
	path := filepath.Join(f.dir, stationID)
	if f.Contains(stationID) {
		ids := []string{stationID}
		if f.label == "favorite" {
			if station, ok := Find(stationID); ok {
				ids = append(ids, station.Aliases...)
			}
		}
		for _, id := range ids {
			if !f.ids[id] {
				continue
			}
			if err := os.Remove(filepath.Join(f.dir, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove %s: %w", f.label, err)
			}
			delete(f.ids, id)
		}
		return nil
	}

	// One marker per station lets changes to different stations save independently.
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return fmt.Errorf("create %s directory: %w", f.label, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(path)
		if statErr != nil {
			return fmt.Errorf("read existing %s: %w", f.label, statErr)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s path for %q is not a regular file", f.label, stationID)
		}
	} else if err != nil {
		return fmt.Errorf("save %s: %w", f.label, err)
	} else if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", f.label, err)
	}
	f.ids[stationID] = true
	return nil
}

func (f *StationMarks) IDs() []string {
	if f == nil {
		return nil
	}
	ids := make([]string, 0, len(f.ids))
	for id := range f.ids {
		ids = append(ids, id)
	}
	return ids
}
