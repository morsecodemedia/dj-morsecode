package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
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
	Owner                string                 `json:",omitempty"`
	Multi                bool                   `json:",omitempty"`
	Invalid              bool                   `json:",omitempty"`
	Marks                []radioCalibrationMark `json:",omitempty"`
}

type radioCalibrationMark struct {
	Sample time.Time
	Offset int64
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
	if err != nil || !current.Until.After(now) {
		return m
	}
	clock := m.RadioLyricsClock
	endpoint := radioEndpointKey(m.CurrentStationID, m.StationEndpoint)
	_ = withStateLock(path, func() error {
		latest, err := readOptionalJSON[radioCalibration](path)
		if err != nil || latest.Station != current.Station || !latest.Until.Equal(current.Until) {
			return err
		}
		if latest.Multi && latest.Owner != "" && latest.Owner != m.QueueOwnerID {
			return nil
		}
		if latest.Station != m.CurrentStationID && (!latest.Multi || latest.Endpoint == "") {
			return nil
		}
		if latest.Multi && (latest.Invalid || latest.Endpoint != "" && (latest.Endpoint != endpoint || latest.Station != m.CurrentStationID)) {
			if latest.Invalid {
				return nil
			}
			latest.Invalid, latest.Usable = true, false
			latest.Marks = nil
			return saveStateJSON(path, latest)
		}
		if latest.Multi && latest.Owner == "" && endpoint != "" {
			latest.Owner = m.QueueOwnerID
		}
		latest.Sample, latest.Endpoint = now, endpoint
		latest.Usable = clock.playing && clock.anchored && clock.track == m.LastTrack && !m.RadioLyricsLiveVersion && len(m.Song.Timeline) > 0 && endpoint != ""
		latest.Position, latest.Correction = m.playbackPosition(), clock.correction
		return saveStateJSON(path, latest)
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
	if len(args) == 1 && (args[0] == "review" || args[0] == "apply") {
		return reviewCalibrationMarks(args[0] == "apply", in, out, now)
	}
	multi := len(args) == 3 && args[0] == "arm" && args[2] == "--multi"
	if multi {
		args = args[:2]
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
			return saveStateJSON(path, radioCalibration{Station: args[1], Until: now.Add(10 * time.Minute), Multi: multi})
		}); err != nil {
			return err
		}
		if multi {
			fmt.Fprintln(out, "Calibration armed. Mark at least three cues, then run dj radio-lyric-calibrate review or apply.")
			return nil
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
		if capture.Invalid {
			return fmt.Errorf("calibration was discarded after the endpoint changed; arm again")
		}
		if !capture.Usable || capture.Endpoint == "" || !capture.Until.After(now) || now.Sub(capture.Sample) < 0 || now.Sub(capture.Sample) > 2*TickRate {
			return fmt.Errorf("no recent anchored lyric sample for the armed station")
		}
		proposed := capture.Correction.Milliseconds() + expected - capture.Position.Milliseconds()
		if proposed < -maxRadioLyricOffsetMS || proposed > maxRadioLyricOffsetMS {
			return fmt.Errorf("proposed offset exceeds the calibration range")
		}
		if capture.Multi {
			return withStateLock(path, func() error {
				latest, err := readOptionalJSON[radioCalibration](path)
				if err != nil {
					return err
				}
				if latest.Invalid || !latest.Multi || latest.Owner != capture.Owner || latest.Endpoint != capture.Endpoint || latest.Until != capture.Until {
					return errStateChanged
				}
				if len(latest.Marks) >= 15 {
					return fmt.Errorf("review the 15 captured marks before adding more")
				}
				if slices.ContainsFunc(latest.Marks, func(mark radioCalibrationMark) bool { return mark.Sample.Equal(capture.Sample) }) {
					return fmt.Errorf("wait for a new playback sample before marking another cue")
				}
				latest.Marks = append(latest.Marks, radioCalibrationMark{capture.Sample, proposed})
				if err := saveStateJSON(path, latest); err != nil {
					return err
				}
				_, err = fmt.Fprintf(out, "Mark %d · proposed correction %+d ms\n", len(latest.Marks), proposed)
				return err
			})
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

func reviewCalibrationMarks(apply bool, in io.Reader, out io.Writer, now time.Time) error {
	path, err := appConfigPath(radioCalibrationFile)
	if err != nil {
		return err
	}
	reviewed, err := readOptionalJSON[radioCalibration](path)
	if err != nil {
		return err
	}
	if !reviewed.Multi || reviewed.Invalid || reviewed.Endpoint == "" || !reviewed.Until.After(now) || len(reviewed.Marks) < 3 {
		return fmt.Errorf("arm a multi-mark session and capture at least three marks on the same endpoint")
	}
	median, spread := calibrationStatistics(reviewed.Marks)
	fmt.Fprintf(out, "%s · %d marks · median correction %+d ms · spread %d ms\n", reviewed.Station, len(reviewed.Marks), median, spread)
	if !apply {
		return nil
	}
	config, err := appConfigPath(radioEndpointOffsetsFile)
	if err != nil {
		return err
	}
	before, err := readOptionalJSON[map[string]int64](config)
	if err != nil {
		return err
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[radioCalibration](path)
		if err != nil {
			return err
		}
		if latest.Invalid || latest.Until != reviewed.Until || latest.Endpoint != reviewed.Endpoint || !slices.Equal(latest.Marks, reviewed.Marks) || !latest.Until.After(time.Now()) {
			return errStateChanged
		}
		return withStateLock(config, func() error {
			offsets, err := readOptionalJSON[map[string]int64](config)
			if err != nil {
				return err
			}
			old, had := before[reviewed.Endpoint]
			current, has := offsets[reviewed.Endpoint]
			if had != has || old != current {
				return errStateChanged
			}
			if offsets == nil {
				offsets = make(map[string]int64)
			}
			offsets[reviewed.Endpoint] = median
			return saveStateJSON(config, offsets)
		})
	})
}
