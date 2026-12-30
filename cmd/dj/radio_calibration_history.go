package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"
)

const radioCalibrationHistoryFile = "radio-lyric-calibration-history.json"

type endpointCorrection struct {
	Milliseconds int64
	Present      bool
}

type endpointCalibrationEdit struct {
	At            time.Time
	Before, After endpointCorrection
	Marks         int
	Spread        int64
}

func correctionAt(offsets map[string]int64, key string) endpointCorrection {
	ms, present := offsets[key]
	return endpointCorrection{ms, present}
}

// changeEndpointCorrection serializes history and offset changes with existing calibration writers.
func changeEndpointCorrection(config, key string, before, after endpointCorrection, marks int, spread int64) error {
	return withStateLock(config, func() error {
		offsets, err := readOptionalJSON[map[string]int64](config)
		if err != nil {
			return err
		}
		if correctionAt(offsets, key) != before {
			return errStateChanged
		}
		if before == after && marks < 3 {
			return nil
		}
		path, err := appConfigPath(radioCalibrationHistoryFile)
		if err != nil {
			return err
		}
		history, err := readOptionalJSON[map[string][]endpointCalibrationEdit](path)
		if err != nil {
			return err
		}
		if history == nil {
			history = make(map[string][]endpointCalibrationEdit)
		}
		if offsets == nil {
			offsets = make(map[string]int64)
		}
		set := func(value endpointCorrection) {
			if value.Present {
				offsets[key] = value.Milliseconds
			} else {
				delete(offsets, key)
			}
		}
		if before != after {
			set(after)
			if err := saveStateJSON(config, offsets); err != nil {
				return err
			}
		}
		edits := append(history[key], endpointCalibrationEdit{time.Now().UTC(), before, after, marks, spread})
		history[key] = edits[max(0, len(edits)-50):]
		if err := saveStateJSON(path, history); err != nil {
			if before == after {
				return err
			}
			set(before)
			return errors.Join(err, saveStateJSON(config, offsets))
		}
		return nil
	})
}

func reviewCalibrationHistory(action, config, key string, current endpointCorrection, args []string, in io.Reader, out io.Writer) error {
	path, err := appConfigPath(radioCalibrationHistoryFile)
	if err != nil {
		return err
	}
	history, err := readOptionalJSON[map[string][]endpointCalibrationEdit](path)
	if err != nil {
		return err
	}
	edits := history[key]
	label := func(c endpointCorrection) string {
		if !c.Present {
			return "station fallback"
		}
		return fmt.Sprintf("%+d ms", c.Milliseconds)
	}
	if action == "history" {
		for i := len(edits) - 1; i >= 0; i-- {
			e := edits[i]
			fmt.Fprintf(out, "%d · %s · %s → %s · %d marks · %d ms spread\n", len(edits)-i, e.At.Format(time.RFC3339), label(e.Before), label(e.After), e.Marks, e.Spread)
		}
		if len(edits) == 0 {
			fmt.Fprintln(out, "No calibration changes recorded for this endpoint.")
		}
		return nil
	}
	n, err := strconv.Atoi(args[3])
	if err != nil || n < 1 || n > len(edits) {
		return fmt.Errorf("choose a change number from calibration history")
	}
	target := edits[len(edits)-n].Before
	if target.Present && (target.Milliseconds < -maxRadioLyricOffsetMS || target.Milliseconds > maxRadioLyricOffsetMS) {
		return fmt.Errorf("historical correction is out of range")
	}
	fmt.Fprintf(out, "Restore this endpoint's correction from %s to %s?\n", label(current), label(target))
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return changeEndpointCorrection(config, key, current, target, 0, 0)
}
