package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

const recordingLyricChoicesFile = "recording-lyric-choices.json"

func recordingLyricChoice(recording string) int {
	if !recordingIDPattern.MatchString(recording) {
		return 0
	}
	path, err := appConfigPath(recordingLyricChoicesFile)
	if err != nil {
		return 0
	}
	choices, err := readOptionalJSON[map[string]int](path)
	if err != nil {
		return 0
	}
	return choices[strings.ToLower(recording)]
}

func manageRecordingLyricChoice(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 2 || !recordingIDPattern.MatchString(args[0]) {
		return fmt.Errorf("use dj lyric-record MUSICBRAINZ_RECORDING_ID LRCLIB_ID|reset")
	}
	id := strings.ToLower(args[0])
	value := 0
	if args[1] != "reset" {
		var err error
		value, err = strconv.Atoi(args[1])
		if err != nil || value <= 0 {
			return fmt.Errorf("provide a positive LRCLIB record ID")
		}
	}
	previous := recordingLyricChoice(id)
	fmt.Fprintf(out, "MusicBrainz recording %s · LRCLIB choice %d → %d (0 clears)\n", id, previous, value)
	if previous == value {
		return nil
	}
	yes, err := confirmTransfer(in, out)
	if err != nil || !yes {
		return err
	}
	path, err := appConfigPath(recordingLyricChoicesFile)
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		choices, err := readOptionalJSON[map[string]int](path)
		if err != nil {
			return err
		}
		if choices[id] != previous {
			return errStateChanged
		}
		if value == 0 {
			delete(choices, id)
		} else {
			if choices == nil {
				choices = make(map[string]int)
			}
			choices[id] = value
		}
		return saveStateJSON(path, choices)
	})
}
