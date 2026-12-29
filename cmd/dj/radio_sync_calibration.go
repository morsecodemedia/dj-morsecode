package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

const radioCalibrationFile = "radio-lyric-calibration.json"
const radioEndpointOffsetsFile = "radio-lyric-endpoint-offsets.json"

type radioCalibration struct {
	Station, Endpoint    string
	Until, Sample        time.Time
	Position, Correction time.Duration
	Usable               bool
}

func radioEndpointKey(station, address string) string {
	if station == "" || address == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(station+"\x00"+address)))
}

func (m model) captureRadioCalibration(now time.Time) model {
	if now.Sub(m.RadioCalibrationChecked) < TickRate {
		return m
	}
	m.RadioCalibrationChecked = now
	path, err := appConfigPath(radioCalibrationFile)
	if err != nil {
		return m
	}
	current, err := readOptionalJSON[radioCalibration](path)
	if err != nil || !current.Until.After(now) || current.Station != m.CurrentStationID {
		return m
	}
	clock := m.RadioLyricsClock
	current.Sample, current.Endpoint = now, radioEndpointKey(m.CurrentStationID, m.StationEndpoint)
	current.Usable = clock.playing && clock.anchored && clock.track == m.LastTrack && !m.RadioLyricsLiveVersion && len(m.Song.Timeline) > 0 && current.Endpoint != ""
	current.Position, current.Correction = m.playbackPosition(), clock.correction
	_ = withStateLock(path, func() error {
		latest, err := readOptionalJSON[radioCalibration](path)
		if err != nil || latest.Station != current.Station || !latest.Until.Equal(current.Until) {
			return err
		}
		return saveStateJSON(path, current)
	})
	return m
}

func runRadioCalibration(args []string, in io.Reader, out io.Writer, now time.Time) error {
	if len(args) > 0 {
		switch args[0] {
		case "list", "compare", "preview", "set", "reset":
			return manageEndpointCalibration(args, in, out)
		}
	}
	if len(args) != 2 {
		return fmt.Errorf("use dj radio-lyric-calibrate arm STATION_ID or mark CUE_MILLISECONDS")
	}
	path, err := appConfigPath(radioCalibrationFile)
	if err != nil {
		return err
	}
	switch args[0] {
	case "arm":
		catalog, err := radio.OpenUserCatalog()
		if err != nil {
			return err
		}
		found := false
		for _, station := range catalog.Stations() {
			if station.ID == args[1] {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("unknown station ID %q", args[1])
		}
		if err := withStateLock(path, func() error {
			return saveStateJSON(path, radioCalibration{Station: args[1], Until: now.Add(10 * time.Minute)})
		}); err != nil {
			return err
		}
		fmt.Fprintln(out, "Calibration armed for ten minutes. When a timed line begins, run dj radio-lyric-calibrate mark CUE_MILLISECONDS.")
	case "mark":
		expected, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || expected < 0 || expected > 30*60*1000 {
			return fmt.Errorf("enter the cue time in milliseconds")
		}
		capture, err := readOptionalJSON[radioCalibration](path)
		if err != nil {
			return err
		}
		if !capture.Usable || capture.Endpoint == "" || !capture.Until.After(now) || now.Sub(capture.Sample) < 0 || now.Sub(capture.Sample) > 2*TickRate {
			return fmt.Errorf("no recent anchored lyric sample for the armed station")
		}
		proposed := capture.Correction.Milliseconds() + expected - capture.Position.Milliseconds()
		if proposed < -maxRadioLyricOffsetMS || proposed > maxRadioLyricOffsetMS {
			return fmt.Errorf("proposed offset exceeds the calibration range")
		}
		fmt.Fprintf(out, "%s · this endpoint · %+d ms → %+d ms\n", capture.Station, capture.Correction.Milliseconds(), proposed)
		approved, err := confirmTransfer(in, out)
		if err != nil || !approved {
			return err
		}
		config, err := appConfigPath(radioEndpointOffsetsFile)
		if err != nil {
			return err
		}
		return withStateLock(path, func() error {
			latest, err := readOptionalJSON[radioCalibration](path)
			if err != nil {
				return err
			}
			if latest.Endpoint != capture.Endpoint || latest.Station != capture.Station || !latest.Until.Equal(capture.Until) {
				return fmt.Errorf("the calibration endpoint changed during review")
			}
			return withStateLock(config, func() error {
				offsets, err := readOptionalJSON[map[string]int64](config)
				if err != nil {
					return err
				}
				if offsets == nil {
					offsets = make(map[string]int64)
				}
				offsets[capture.Endpoint] = proposed
				return saveStateJSON(config, offsets)
			})
		})
	default:
		return fmt.Errorf("use arm or mark for radio lyric calibration")
	}
	return nil
}
