package radio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFavoritesPersistIndependentChanges(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "favorites")
	open := func() *Favorites {
		t.Helper()
		favorites, err := openFavorites(dir)
		if err != nil {
			t.Fatal(err)
		}
		return favorites
	}
	first, second := open(), open()
	if err := first.Toggle("z100"); err != nil {
		t.Fatal(err)
	}
	if err := second.Toggle("wxpn"); err != nil {
		t.Fatal(err)
	}
	reopened := open()
	if !reopened.Contains("z100") || !reopened.Contains("wxpn") {
		t.Fatal("saving the second station lost the first favorite")
	}
	if err := reopened.Toggle("z100"); err != nil {
		t.Fatal(err)
	}
	reopened = open()
	if reopened.Contains("z100") || !reopened.Contains("wxpn") {
		t.Fatal("removing the first favorite affected another station")
	}
}

func TestFavoritesRejectConflictingPath(t *testing.T) {
	dir := t.TempDir()
	favorites, err := openFavorites(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "z100"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := favorites.Toggle("z100"); err == nil || favorites.Contains("z100") {
		t.Fatal("a failed write should leave the station unmarked")
	}
}
