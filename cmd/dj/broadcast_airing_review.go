package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type airingLogEvent struct {
	ElapsedMS int64  `json:"elapsed_ms"`
	Event     string `json:"event"`
	Slot      int    `json:"slot,omitempty"`
	PCMBytes  int64  `json:"pcm_bytes,omitempty"`
}

const airingBytesPerSecond = rehearsalSampleRate * rehearsalFrameSize

func openAiringWAV(path string) (*os.File, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	info, statErr := file.Stat()
	header := make([]byte, 44)
	_, readErr := io.ReadFull(file, header)
	size := int64(binary.LittleEndian.Uint32(header[40:]))
	var expected bytes.Buffer
	_ = writeRehearsalWAVHeader(&expected, uint32(size))
	if statErr != nil || !info.Mode().IsRegular() || readErr != nil || !bytes.Equal(header, expected.Bytes()) ||
		size%rehearsalFrameSize != 0 || info.Size() != size+44 {
		_ = file.Close()
		return nil, 0, fmt.Errorf("choose a finalized DJ MorseCode program WAV")
	}
	return file, size, nil
}

func readAiringLog(path string) ([]airingLogEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(io.LimitReader(file, (2<<20)+1))
	scanner.Buffer(make([]byte, 1024), 4096)
	var events []airingLogEvent
	var total int
	for scanner.Scan() {
		total += len(scanner.Bytes()) + 1
		var event airingLogEvent
		if total > 2<<20 || len(events) >= 20000 || json.Unmarshal(scanner.Bytes(), &event) != nil ||
			event.ElapsedMS < 0 || event.ElapsedMS > int64(48*time.Hour/time.Millisecond) || event.PCMBytes < 0 {
			return nil, fmt.Errorf("invalid or oversized program event log")
		}
		events = append(events, event)
	}
	return events, scanner.Err()
}

func reviewAiring(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 2 {
		return scoreBroadcastRehearsal(args[0], args[1], out)
	}
	if len(args) != 5 || args[1] != "--clip" {
		return fmt.Errorf("use broadcast-review AIRING.wav RUNDOWN.json or AIRING.wav --clip START END OUTPUT.wav")
	}
	file, size, err := openAiringWAV(args[0])
	if err != nil {
		return err
	}
	defer file.Close()
	start, e1 := time.ParseDuration(args[2])
	end, e2 := time.ParseDuration(args[3])
	total := time.Duration(size) * time.Second / airingBytesPerSecond
	if e1 != nil || e2 != nil || start < 0 || end <= start || end > total {
		return fmt.Errorf("choose increasing offsets inside the %s recording, such as 10s and 1m", total)
	}
	first := int64(start) * rehearsalSampleRate / int64(time.Second) * rehearsalFrameSize
	last := int64(end) * rehearsalSampleRate / int64(time.Second) * rehearsalFrameSize
	if last <= first {
		return fmt.Errorf("choose a clip containing at least one audio frame")
	}
	fmt.Fprintf(out, "Export %s–%s (%s) from %q to a new private WAV?\n", start, end, end-start, args[0])
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	output, err := stateFile(args[4])
	if err != nil {
		return err
	}
	err = writeRehearsalWAVHeader(output, uint32(last-first))
	if err == nil {
		_, err = io.CopyN(output, io.NewSectionReader(file, first+44, last-first), last-first)
	}
	return finishStateExport(output, err)
}

func scoreBroadcastRehearsal(wav, rundown string, out io.Writer) error {
	file, size, err := openAiringWAV(wav)
	if err != nil {
		return err
	}
	defer file.Close()
	events, err := readAiringLog(wav + ".events.jsonl")
	if err != nil {
		return err
	}
	r, err := readOfflineAuditFile[broadcastRundown](rundown, 256<<10)
	if err != nil || len(r.Segments) == 0 || len(r.Segments) > 250 {
		return fmt.Errorf("choose a valid source rundown")
	}
	var run []airingLogEvent
	var stop airingLogEvent
	for _, event := range events {
		switch event.Event {
		case "automation-start":
			run, stop = nil, airingLogEvent{}
		case "cue":
			if event.Slot > 0 {
				run = append(run, event)
			}
		case "stopped", "rundown-complete", "interrupted":
			stop = event
		}
	}
	if len(run) == 0 {
		return fmt.Errorf("no timed cues found in this recording")
	}
	if stop.ElapsedMS < run[len(run)-1].ElapsedMS {
		stop = airingLogEvent{ElapsedMS: events[len(events)-1].ElapsedMS, PCMBytes: size}
	}
	base := run[0].ElapsedMS
	var planned int64
	for i, segment := range r.Segments {
		if segment.Seconds < 1 || segment.Seconds > 86400 {
			return fmt.Errorf("invalid rundown segment duration")
		}
		expected := int64(segment.Seconds) * 1000
		found := false
		for index, cue := range run {
			if cue.Slot != i+1 {
				continue
			}
			found = true
			end := stop
			if index+1 < len(run) {
				end = run[index+1]
			}
			silence, err := airingSilence(file, size, cue.PCMBytes, end.PCMBytes)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%d · %q · planned %d ms · cue offset %+d ms · duration change %+d ms", i+1,
				segment.Title, planned, cue.ElapsedMS-base-planned, end.ElapsedMS-cue.ElapsedMS-expected)
			if silence > 0 && !strings.EqualFold(segment.Kind, "live") {
				fmt.Fprintf(out, " · %s digital silence", silence.Round(time.Millisecond))
			}
			fmt.Fprintln(out)
			break
		}
		if !found {
			fmt.Fprintf(out, "%d · %q · planned %d ms · cue not reached\n", i+1, segment.Title, planned)
		}
		planned += expected
	}
	return nil
}

func airingSilence(file *os.File, size, start, end int64) (time.Duration, error) {
	if start > end || end > size || start%4 != 0 || end%4 != 0 {
		return 0, fmt.Errorf("program event offset is outside the recording")
	}
	reader := io.NewSectionReader(file, 44+start, end-start)
	var block [3840]byte
	var silence int64
	for {
		n, err := io.ReadFull(reader, block[:])
		for i := 0; i+3 < n; i += 4 {
			if binary.LittleEndian.Uint32(block[i:]) == 0 {
				silence += 4
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	return time.Duration(silence) * time.Second / airingBytesPerSecond, nil
}
