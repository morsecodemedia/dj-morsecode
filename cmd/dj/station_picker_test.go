package main

import (
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestFavoriteStationsFromHome(t *testing.T) {
	config := t.TempDir()
	if os.PathSeparator == '\\' {
		t.Setenv("AppData", config)
	} else {
		t.Setenv("HOME", config)
		t.Setenv("XDG_CONFIG_HOME", config)
	}
	open := func() model {
		t.Helper()
		favorites, err := radio.OpenUserFavorites()
		if err != nil {
			t.Fatal(err)
		}
		return model{Favorites: favorites, Width: 80, Height: 24}
	}
	press := func(m model, key tea.KeyMsg) model {
		next, _ := m.Update(key)
		return next.(model)
	}
	m, _ := open().applyControlAction(controls.ActionOpenStations)
	m = press(m.(model), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	first := radio.Stations[0]
	if view := m.(model).View(); !strings.Contains(view, "★ "+first.Name) {
		t.Fatalf("expected a favorite marker in the station picker: %s", view)
	}

	home := open()
	for index, item := range homeItems {
		if item.Action == controls.ActionOpenFavoriteStations {
			home.HomeIndex = index
			break
		}
	}
	picker := press(home, tea.KeyMsg{Type: tea.KeyEnter})
	items := picker.stationPickerItems()
	if !picker.StationPickerOpen || !picker.FavoriteStationsOnly ||
		len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("expected the saved station in the favorites picker: %+v", items)
	}
	picker = press(picker, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	picker = press(picker, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(picker.View(), "No favorites yet.") || open().Favorites.Contains(first.ID) {
		t.Fatal("removing the last favorite should persist and leave a usable empty list")
	}
}
