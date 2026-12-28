package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

const recordingLyricOffsetsFile = "recording-lyric-offsets.json"

func readRecordingLyricOffset(recording string) time.Duration {
	if !recordingIDPattern.MatchString(recording) {
		return 0
	}
	path, err := appConfigPath(recordingLyricOffsetsFile)
	if err != nil {
		return 0
	}
	offsets, err := readOptionalJSON[map[string]int64](path)
	if err != nil {
		return 0
	}
	return time.Duration(min(maxRadioLyricOffsetMS, max(-maxRadioLyricOffsetMS, offsets[strings.ToLower(recording)]))) * time.Millisecond
}

func manageRecordingLyricOffsets(args []string, out io.Writer) error {
	path, err := appConfigPath(recordingLyricOffsetsFile)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		offsets, err := readOptionalJSON[map[string]int64](path)
		if err != nil {
			return err
		}
		for _, recording := range slices.Sorted(maps.Keys(offsets)) {
			fmt.Fprintf(out, "%s · %+d ms\n", recording, offsets[recording])
		}
		if len(offsets) == 0 {
			fmt.Fprintln(out, "No recording lyric offsets configured.")
		}
		return nil
	}
	if len(args) != 2 || !recordingIDPattern.MatchString(args[0]) {
		return fmt.Errorf("use dj lyric-shift [MUSICBRAINZ_RECORDING_ID MILLISECONDS|reset]")
	}
	var offset int64
	if args[1] != "reset" {
		offset, err = strconv.ParseInt(args[1], 10, 64)
		if err != nil || offset < -maxRadioLyricOffsetMS || offset > maxRadioLyricOffsetMS {
			return fmt.Errorf("offset must be between -30000 and 30000 milliseconds")
		}
	}
	return withStateLock(path, func() error {
		offsets, err := readOptionalJSON[map[string]int64](path)
		if err != nil {
			return err
		}
		key := strings.ToLower(args[0])
		if args[1] == "reset" {
			delete(offsets, key)
		} else {
			if offsets == nil {
				offsets = make(map[string]int64)
			}
			offsets[key] = offset
		}
		return saveStateJSON(path, offsets)
	})
}

func (m model) lyricPlaybackPosition() time.Duration {
	return max(0, m.playbackPosition()+m.RecordingLyricOffset)
}
