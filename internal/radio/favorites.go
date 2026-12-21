package radio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Favorites struct {
	dir string
	ids map[string]bool
}

func OpenUserFavorites() (*Favorites, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("locate favorites: %w", err)
	}
	return openFavorites(filepath.Join(dir, "dj-morsecode", "favorites"))
}

func openFavorites(dir string) (*Favorites, error) {
	favorites := &Favorites{dir: dir, ids: make(map[string]bool)}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return favorites, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read favorites: %w", err)
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			favorites.ids[entry.Name()] = true
		}
	}
	return favorites, nil
}

func (f *Favorites) Contains(stationID string) bool {
	return f != nil && f.ids[stationID]
}

func (f *Favorites) Toggle(stationID string) error {
	if !filepath.IsLocal(stationID) || filepath.Base(stationID) != stationID || stationID == "." {
		return fmt.Errorf("invalid favorite station ID %q", stationID)
	}
	path := filepath.Join(f.dir, stationID)
	if f.Contains(stationID) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove favorite: %w", err)
		}
		delete(f.ids, stationID)
		return nil
	}

	// One marker per station lets changes to different stations save independently.
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return fmt.Errorf("create favorites directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(path)
		if statErr != nil {
			return fmt.Errorf("read existing favorite: %w", statErr)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("favorite path for %q is not a regular file", stationID)
		}
	} else if err != nil {
		return fmt.Errorf("save favorite: %w", err)
	} else if err := file.Close(); err != nil {
		return fmt.Errorf("close favorite: %w", err)
	}
	f.ids[stationID] = true
	return nil
}
