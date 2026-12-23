package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func exportListeningPreferences(state *portableState) error {
	hidden, err := radio.OpenUserHiddenStations()
	if err != nil {
		return err
	}
	reduced, err := radio.OpenUserReducedStations()
	if err != nil {
		return err
	}
	dir, err := djSetFolder()
	if err != nil {
		return err
	}
	state.DJSets, err = readSavedDJSets(dir)
	state.HiddenStations, state.ReducedStations = hidden.IDs(), reduced.IDs()
	slices.Sort(state.HiddenStations)
	slices.Sort(state.ReducedStations)
	return err
}

type reviewedListeningPreferences struct {
	Hidden, Reduced []string
	Dir             string
	Sets            []savedDJSet
}

func reviewListeningPreferences(state portableState, out io.Writer) (reviewedListeningPreferences, error) {
	var plan reviewedListeningPreferences
	if len(state.HiddenStations)+len(state.ReducedStations)+len(state.DJSets) == 0 {
		return plan, nil
	}
	hidden, err := radio.OpenUserHiddenStations()
	if err != nil {
		return plan, err
	}
	reduced, err := radio.OpenUserReducedStations()
	if err != nil {
		return plan, err
	}
	plan.Hidden = newPreferenceMarks(state.HiddenStations, hidden)
	plan.Reduced = newPreferenceMarks(state.ReducedStations, reduced)
	if len(plan.Hidden) > 0 {
		favorites, err := radio.OpenUserFavorites()
		if err != nil {
			return plan, err
		}
		for _, id := range plan.Hidden {
			if favorites.Contains(id) || slices.Contains(state.Favorites, id) {
				fmt.Fprintf(out, "Station %q will be both favorited and hidden. The favorite is kept.\n", id)
			}
		}
	}
	plan.Dir, err = djSetFolder()
	if err != nil {
		return plan, err
	}
	seen := make(map[string]savedDJSet)
	if len(state.DJSets) > 0 {
		existing, err := readSavedDJSets(plan.Dir)
		if err != nil {
			return plan, err
		}
		for _, set := range existing {
			seen[set.filename()] = set
		}
	}
	for _, set := range state.DJSets {
		if !set.valid() {
			return plan, fmt.Errorf("portable state contains an invalid DJ Set")
		}
		key := set.filename()
		if current, ok := seen[key]; ok {
			if current != set {
				fmt.Fprintf(out, "DJ Set %q already exists. Keeping the local or first reviewed set.\n", set.Name)
			}
			continue
		}
		if _, err := os.Lstat(filepath.Join(plan.Dir, key)); err == nil {
			fmt.Fprintf(out, "DJ Set %q has an existing local file. Keeping it.\n", set.Name)
			continue
		} else if !os.IsNotExist(err) {
			return plan, err
		}
		seen[key] = set
		plan.Sets = append(plan.Sets, set)
	}
	fmt.Fprintf(out, "Add %d hidden stations, %d Less like this marks, and %d named DJ Sets. Existing preferences are kept.\n",
		len(plan.Hidden), len(plan.Reduced), len(plan.Sets))
	return plan, nil
}

func newPreferenceMarks(ids []string, marks *radio.StationMarks) []string {
	input := slices.Clone(ids)
	slices.Sort(input)
	return slices.DeleteFunc(slices.Compact(input), marks.Contains)
}

func (p reviewedListeningPreferences) save() error {
	for _, group := range []struct {
		IDs  []string
		Open func() (*radio.StationMarks, error)
	}{
		{p.Hidden, radio.OpenUserHiddenStations},
		{p.Reduced, radio.OpenUserReducedStations},
	} {
		if len(group.IDs) == 0 {
			continue
		}
		marks, err := group.Open()
		if err != nil {
			return err
		}
		for _, id := range group.IDs {
			if !marks.Contains(id) {
				if err := marks.Toggle(id); err != nil {
					return err
				}
			}
		}
	}
	for _, set := range p.Sets {
		if err := writeStateJSON(filepath.Join(p.Dir, set.filename()), set, false); err != nil && !os.IsExist(err) {
			return err
		}
	}
	return nil
}
