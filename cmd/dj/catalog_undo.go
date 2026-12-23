package main

import (
	"fmt"
	"io"
	"reflect"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func undoStationCatalog(input io.Reader, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	rollback, err := catalog.ReviewRollback()
	if err != nil {
		return err
	}
	before, err := rollback.StationsBefore()
	if err != nil {
		return err
	}
	byID := make(map[string]radio.Station)
	for _, station := range catalog.Stations() {
		byID[station.ID] = station
	}
	for _, station := range before {
		current, exists := byID[station.ID]
		delete(byID, station.ID)
		if !exists {
			fmt.Fprintf(out, "Restore %q [%s]\n", station.Name, station.ID)
		} else if !reflect.DeepEqual(current, station) {
			fmt.Fprintf(out, "Revert %q [%s]\n", station.Name, station.ID)
			if err := showCatalogChanges(out, current, station); err != nil {
				return err
			}
		}
	}
	for _, station := range catalog.Stations() {
		if _, exists := byID[station.ID]; exists {
			fmt.Fprintf(out, "Remove %q [%s]\n", station.Name, station.ID)
		}
	}
	ok, err := confirmTransfer(input, out)
	if err != nil || !ok {
		return err
	}
	if err := rollback.Apply(); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Catalog change undone. Relaunch to apply changes.")
	return err
}
