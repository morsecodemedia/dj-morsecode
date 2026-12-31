package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

type broadcastRecording struct {
	wav, log                     *os.File
	bytes                        atomic.Uint32
	silentFrames, clippedSamples uint64
	started                      time.Time
}

func openBroadcastRecording(path string, now time.Time) (*broadcastRecording, error) {
	wav, err := stateFile(path)
	if err != nil {
		return nil, err
	}
	log, err := stateFile(path + ".events.jsonl")
	if err != nil {
		_ = wav.Close()
		_ = os.Remove(path)
		return nil, err
	}
	if err := writeRehearsalWAVHeader(wav, 0); err != nil {
		_ = wav.Close()
		_ = log.Close()
		_ = os.Remove(path)
		_ = os.Remove(path + ".events.jsonl")
		return nil, err
	}
	return &broadcastRecording{wav: wav, log: log, started: now}, nil
}

func (r *broadcastRecording) Write(p []byte) (int, error) {
	if len(p)%rehearsalFrameSize != 0 || uint64(r.bytes.Load())+uint64(len(p)) > (1<<32)-44 {
		return 0, fmt.Errorf("recording reached the WAV size limit")
	}
	n, err := r.wav.Write(p)
	r.bytes.Add(uint32(n))
	for i := 0; i+3 < n; i += 4 {
		left, right := int16(binary.LittleEndian.Uint16(p[i:])), int16(binary.LittleEndian.Uint16(p[i+2:]))
		if left == 0 && right == 0 {
			r.silentFrames++
		}
		for _, sample := range [2]int16{left, right} {
			if sample == 32767 || sample == -32768 {
				r.clippedSamples++
			}
		}
	}
	return n, err
}

func (r *broadcastRecording) event(label string, slot int, now time.Time) error {
	if r == nil {
		return nil
	}
	return json.NewEncoder(r.log).Encode(airingLogEvent{
		ElapsedMS: max(0, now.Sub(r.started).Milliseconds()), Event: label, Slot: slot, PCMBytes: int64(r.bytes.Load()),
	})
}

func (r *broadcastRecording) close(out io.Writer) error {
	if r == nil {
		return nil
	}
	var writeErr error
	if _, err := r.wav.Seek(0, io.SeekStart); err != nil {
		writeErr = err
	} else {
		writeErr = writeRehearsalWAVHeader(r.wav, r.bytes.Load())
	}
	duration := time.Duration(r.bytes.Load()) * time.Second / (rehearsalSampleRate * rehearsalFrameSize)
	silence := time.Duration(r.silentFrames) * time.Second / rehearsalSampleRate
	_, err := fmt.Fprintf(out, "Program recording: %s · silence %s · %d clipped samples.\n", duration.Round(time.Millisecond), silence.Round(time.Millisecond), r.clippedSamples)
	return errors.Join(writeErr, err, r.wav.Close(), r.log.Close())
}

func broadcastCommandEvent(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	switch fields[0] {
	case "auto", "take", "crossfade", "host", "return", "mute", "unmute", "bed-stop", "stop":
		return fields[0] + "-requested"
	default:
		return ""
	}
}
