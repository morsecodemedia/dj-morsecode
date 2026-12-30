package main

import (
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func manageEndpointCalibration(args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("provide a station ID")
	}
	action, id := args[0], args[1]
	valid := action == "list" && len(args) == 2 || action == "compare" && len(args) == 4 || (action == "history" || action == "drift" || action == "reset") && len(args) == 3 || action == "undo" && len(args) == 4 || (action == "preview" || action == "set") && len(args) == 4
	if !valid {
		return fmt.Errorf("use list STATION_ID, preview/set STATION_ID ENDPOINT MILLISECONDS, compare STATION_ID FIRST SECOND, or history/drift/reset STATION_ID ENDPOINT")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	index := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == id })
	if index < 0 {
		return fmt.Errorf("unknown station ID %q", id)
	}
	return reviewEndpointCalibration(stations[index], args, in, out)
}

func reviewEndpointCalibration(station radio.Station, args []string, in io.Reader, out io.Writer) error {
	addresses := station.Endpoints(radio.StreamPreference{})
	config, err := appConfigPath(radioEndpointOffsetsFile)
	if err != nil {
		return err
	}
	offsets, err := readOptionalJSON[map[string]int64](config)
	if err != nil {
		return err
	}
	fallback, calibrated, err := readRadioLyricCorrection(station.ID)
	if err != nil {
		return err
	}
	fallbackLabel := "uncalibrated"
	if calibrated {
		fallbackLabel = fmt.Sprintf("%+d ms station fallback", fallback.Milliseconds())
	}
	if args[0] == "compare" {
		first, e1 := strconv.Atoi(args[2])
		second, e2 := strconv.Atoi(args[3])
		if e1 != nil || e2 != nil || first < 1 || second < 1 || first > len(addresses) || second > len(addresses) || first == second {
			return fmt.Errorf("choose two distinct endpoints from list %s", station.ID)
		}
		effective := func(index int) (int64, string) {
			if v, ok := offsets[radioEndpointKey(station.ID, addresses[index-1])]; ok {
				return v, "endpoint override"
			}
			if calibrated {
				return fallback.Milliseconds(), "station fallback"
			}
			return 0, "uncalibrated"
		}
		a, aSource := effective(first)
		b, bSource := effective(second)
		_, err := fmt.Fprintf(out, "%s · endpoint %d %+d ms (%s) → endpoint %d %+d ms (%s) · failover changes correction by %+d ms\n", station.ID, first, a, aSource, second, b, bSource, b-a)
		return err
	}

	if args[0] == "list" {
		for i, address := range addresses {
			u, err := url.Parse(address)
			if err != nil {
				return err
			}
			role := "backup"
			if i == 0 {
				role = "primary"
			}
			label := fallbackLabel
			if value, ok := offsets[radioEndpointKey(station.ID, address)]; ok {
				label = fmt.Sprintf("%+d ms endpoint offset", value)
			}
			fmt.Fprintf(out, "%d · %s · %s · %s\n", i+1, role, u.Hostname(), label)
		}
		return nil
	}
	index, err := strconv.Atoi(args[2])
	if err != nil || index < 1 || index > len(addresses) {
		return fmt.Errorf("choose an endpoint number from list %s", station.ID)
	}
	key := radioEndpointKey(station.ID, addresses[index-1])
	if args[0] == "drift" {
		current := correctionAt(offsets, key)
		if !current.Present && calibrated {
			current = endpointCorrection{Milliseconds: fallback.Milliseconds(), Present: true}
		}
		return reportCalibrationDrift(key, current, out)
	}
	if args[0] == "history" || args[0] == "undo" {
		return reviewCalibrationHistory(args[0], config, key, correctionAt(offsets, key), args, in, out)
	}

	old, present := offsets[key]
	before := fallbackLabel
	if present {
		before = fmt.Sprintf("%+d ms endpoint offset", old)
	}
	after := fallbackLabel
	var value int64
	reset := args[0] == "reset"
	if !reset {
		value, err = strconv.ParseInt(args[3], 10, 64)
		if err != nil || value < -maxRadioLyricOffsetMS || value > maxRadioLyricOffsetMS {
			return fmt.Errorf("offset must be within ±%d milliseconds", maxRadioLyricOffsetMS)
		}
		after = fmt.Sprintf("%+d ms endpoint offset", value)
	}
	fmt.Fprintf(out, "%s · endpoint %d · %s → %s\n", station.ID, index, before, after)
	if args[0] == "preview" || reset && !present || !reset && present && old == value {
		return nil
	}
	yes, err := confirmTransfer(in, out)
	if err != nil || !yes {
		return err
	}
	return changeEndpointCorrection(config, key, endpointCorrection{old, present}, endpointCorrection{value, !reset}, 0, 0)
}
