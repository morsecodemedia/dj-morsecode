package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

func rehearseLiveRundown(ctx context.Context, args []string, in io.Reader, out io.Writer) (err error) {
	if len(args) < 3 || args[1] != "--rundown" {
		return fmt.Errorf("use dj broadcast-rehearse-live OUTPUT.wav --rundown FILE.json [--cue-device DEVICE] [--mic-check MICROPHONE]")
	}
	var inputDevice string
	options := make([]string, 0, len(args)-1)
	for i := 1; i+1 < len(args); i += 2 {
		if args[i] == "--mic-check" && inputDevice == "" && args[i+1] != "" {
			inputDevice = args[i+1]
		} else if args[i] == "--rundown" || args[i] == "--cue-device" {
			options = append(options, args[i:i+2]...)
		} else {
			return fmt.Errorf("unknown or duplicate rehearsal option")
		}
	}
	if len(args)%2 == 0 || len(options) < 2 {
		return fmt.Errorf("each rehearsal option requires a value")
	}
	program, err := newLiveProgram(ctx, options)
	if err != nil {
		return err
	}
	program.ffmpeg, err = exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("install ffmpeg to rehearse local audio")
	}
	if inputDevice != "" {
		if err := checkRehearsalMicrophone(ctx, program.ffmpeg, inputDevice, out); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer program.stopProgramAudio()
	defer program.endCue()
	started := time.Now()
	record, err := openBroadcastRecording(args[0], started)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, record.close(out)) }()
	if err := record.event("local-rehearsal", 0, started); err != nil {
		return err
	}
	fmt.Fprintln(out, "Local rehearsal with a silent microphone. Commands: auto, fallback NUMBER, host, return, next, cue NUMBER, take NUMBER, stop.")
	commands := make(chan string)
	go func() {
		defer close(commands)
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			select {
			case commands <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	frames := time.NewTicker(20 * time.Millisecond)
	defer frames.Stop()
	mic := &liveMicControls{}
	mic.muted.Store(true)
	quiet := make([]byte, livePCMBlockBytes)
	slot := 0
	for {
		select {
		case <-ctx.Done():
			return record.event("stopped", slot, time.Now())
		case now := <-frames.C:
			running := !program.clock.started.IsZero()
			program.tickHybrid(ctx, mic, now, out)
			if running && program.clock.started.IsZero() {
				if err := record.event("rundown-complete", slot, now); err != nil {
					return err
				}
			}
			if slot != program.clock.index {
				slot = program.clock.index
				if err := record.event("cue", slot, now); err != nil {
					return err
				}
			}
			clear(quiet)
			program.mixer.mix(quiet, 0)
			if _, err := record.Write(quiet); err != nil {
				return err
			}
		case line, ok := <-commands:
			if !ok || strings.TrimSpace(line) == "stop" {
				return record.event("stopped", slot, time.Now())
			}
			if label := broadcastCommandEvent(line); label != "" {
				if err := record.event(label, slot, time.Now()); err != nil {
					return err
				}
			}
			wasRunning := !program.clock.started.IsZero()
			now := time.Now()
			handled := program.hybridCommand(ctx, mic, line, true, now, out)
			if !wasRunning && !program.clock.started.IsZero() {
				slot = program.clock.index
				if err := record.event("automation-start", slot, now); err != nil {
					return err
				}
				if err := record.event("cue", slot, now); err != nil {
					return err
				}
			}
			if !handled && !program.command(ctx, line, true, out) {
				if strings.TrimSpace(line) == "unmute" && !program.clock.started.IsZero() && !program.clock.hosting {
					fmt.Fprintln(out, "Use host at a live cue while the rundown is active.")
					continue
				}
				applyLiveMicCommand(mic, line, true, time.Since(started), out)
			}
		case cueErr := <-program.cueDone:
			program.stopCue, program.cueDone = nil, nil
			if cueErr != nil {
				fmt.Fprintln(out, cueErr)
			}
		case bedErr := <-program.bedDone:
			program.handleBedError(ctx, bedErr, out)
		}
	}
}

// Probe a bounded amount of PCM and discard it before creating rehearsal files.
func checkRehearsalMicrophone(ctx context.Context, ffmpeg, device string, out io.Writer) error {
	args, err := micCaptureArgs(device)
	if err != nil {
		return err
	}
	args = append(args[:len(args)-1], "-t", "2", "pipe:1")
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	fmt.Fprintln(out, "Speak now for the two-second microphone check.")
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	cmd.Env = broadcastEncoderEnvironment()
	pcm, err := cmd.Output()
	if err != nil || len(pcm) < livePCMBlockBytes {
		return fmt.Errorf("microphone check produced no usable audio; check device and input permissions")
	}
	var peak, clipped int
	for i := 0; i+1 < len(pcm); i += 2 {
		sample := int(int16(binary.LittleEndian.Uint16(pcm[i:])))
		peak = max(peak, sample, -sample)
		if sample == 32767 || sample == -32768 {
			clipped++
		}
	}
	fmt.Fprintf(out, "Microphone peak %d of 32768 · %d clipped samples.\n", peak, clipped)
	if int64(peak) < liveSpeechPeak {
		fmt.Fprintln(out, "Microphone is quiet. Check its level before going live.")
	}
	return nil
}
