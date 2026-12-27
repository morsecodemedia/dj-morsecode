package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

const radioLyricOffsetsFile = "radio-lyric-offsets.json"
const maxRadioLyricOffsetMS = 30000

func manageRadioLyricOffsets(args []string, out io.Writer) error {
	path, err := appConfigPath(radioLyricOffsetsFile)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		offsets, err := readOptionalJSON[map[string]int64](path)
		if err != nil {
			return err
		}
		for _, id := range slices.Sorted(maps.Keys(offsets)) {
			fmt.Fprintf(out, "%s · %+d ms\n", id, offsets[id])
		}
		if len(offsets) == 0 {
			fmt.Fprintln(out, "No radio lyric offsets configured.")
		}
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf("use dj radio-lyric-offset [STATION_ID MILLISECONDS|reset]")
	}
	specified := args[0]
	change := args[1]
	var offset int64
	if change != "reset" {
		catalog, err := radio.OpenUserCatalog()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(catalog.Stations(), func(station radio.Station) bool { return station.ID == specified }) {
			return fmt.Errorf("unknown station ID %q", specified)
		}
		offset, err = strconv.ParseInt(change, 10, 64)
		if err != nil || offset < -maxRadioLyricOffsetMS || offset > maxRadioLyricOffsetMS {
			return fmt.Errorf("choose an offset between -%d and %d milliseconds", maxRadioLyricOffsetMS, maxRadioLyricOffsetMS)
		}
	}
	if err := withStateLock(path, func() error {
		offsets, err := readOptionalJSON[map[string]int64](path)
		if err != nil {
			return err
		}
		if change == "reset" {
			delete(offsets, specified)
		} else {
			if offsets == nil {
				offsets = make(map[string]int64)
			}
			offsets[specified] = offset
		}
		return saveStateJSON(path, offsets)
	}); err != nil {
		return err
	}
	fmt.Fprintln(out, "Radio lyric calibration was saved. Running sessions reload it during playback.")
	return nil
}
