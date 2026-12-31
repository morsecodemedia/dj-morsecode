package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type liveMicControls struct {
	muted atomic.Bool
	gain  atomic.Int64
	peak  atomic.Int64
}

func (mic *liveMicControls) apply(pcm []byte) {
	gain := mic.gain.Load()
	if mic.muted.Load() {
		gain = 0
	}
	var peak int64
	for i := 0; i+1 < len(pcm); i += 2 {
		sample := int64(int16(binary.LittleEndian.Uint16(pcm[i:]))) * gain / 100
		sample = min(32767, max(-32768, sample))
		peak = max(peak, sample, -sample)
		binary.LittleEndian.PutUint16(pcm[i:], uint16(int16(sample)))
	}
	mic.peak.Store(peak)
}

func micCaptureArgs(device string) ([]string, error) {
	if strings.TrimSpace(device) == "" || strings.ContainsAny(device, "\r\n") || len(device) > 200 {
		return nil, fmt.Errorf("choose a microphone device")
	}
	args := []string{"-nostdin", "-loglevel", "error"}
	switch runtime.GOOS {
	case "darwin":
		// AVFoundation's empty video selector keeps capture audio-only.
		if strings.Contains(device, ":") {
			return nil, fmt.Errorf("choose an AVFoundation audio device name or index")
		}
		args = append(args, "-f", "avfoundation", "-i", ":"+device)
	case "linux":
		args = append(args, "-f", "pulse", "-i", device)
	default:
		return nil, fmt.Errorf("live microphone capture supports macOS and PulseAudio-compatible Linux")
	}
	return append(args, "-map", "0:a:0", "-ac", "2", "-ar", "48000", "-f", "s16le", "pipe:1"), nil
}

func broadcastLive(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("use dj broadcast-live DESTINATION.json MICROPHONE [--rundown FILE.json [--cue-device MPV_DEVICE]] [--record OUTPUT.wav]")
	}
	destination, address, err := readBroadcastDestination(args[0])
	if err != nil {
		return err
	}
	captureArgs, err := micCaptureArgs(args[1])
	if err != nil {
		return err
	}
	program, err := newLiveProgram(ctx, args[2:])
	if err != nil {
		return err
	}
	password := providerCredential("broadcast")
	if password == "" || len(password) > 4096 {
		return fmt.Errorf("set %s before going live", broadcastPasswordEnv)
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("install ffmpeg with a microphone input and libopus")
	}
	program.ffmpeg = ffmpeg
	input := bufio.NewScanner(in)
	if program.mixer.publicTitle != "" {
		fmt.Fprintf(out, "Public on-air title %q\n", program.mixer.publicTitle)
	}
	fmt.Fprintf(out, "Connect the muted microphone to %s%s? Enter yes to continue.\n", address.Host, address.EscapedPath())
	if !input.Scan() {
		return input.Err()
	}
	if !strings.EqualFold(strings.TrimSpace(input.Text()), "yes") {
		return nil
	}
	return withBroadcastMount(address, func() (err error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer program.stopProgramAudio()
		defer program.endCue()
		started := time.Now()
		var record *broadcastRecording
		if program.recordPath != "" {
			record, err = openBroadcastRecording(program.recordPath, started)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, record.close(out)) }()
		}
		mic := &liveMicControls{}
		mic.gain.Store(100)
		mic.muted.Store(true)
		commands := make(chan string)
		go func() {
			defer close(commands)
			for input.Scan() {
				select {
				case commands <- input.Text():
				case <-ctx.Done():
					return
				}
			}
		}()
		startAttempt := func() (*liveBroadcastAttempt, error) {
			return startBroadcastAttempt(ctx, address, destination, password, ffmpeg, captureArgs, mic, program.mixer, record)
		}
		attempt, err := startAttempt()
		if err != nil {
			return errors.Join(err, record.event("connection-failed", 0, time.Now()))
		}
		defer func() {
			if attempt != nil {
				attempt.stop()
			}
		}()
		clock := time.NewTicker(100 * time.Millisecond)
		defer clock.Stop()
		onAir, lastMicOpen := false, false
		tries, slot, interruptedSlot := 0, 0, 0
		var lastBed *liveBed
		var retry <-chan time.Time
		var accepted <-chan error
		var result <-chan error
		accepted, result = attempt.accepted, attempt.result
		for {
			select {
			case err := <-accepted:
				accepted = nil
				if err != nil {
					return errors.Join(err, record.event("source-rejected", slot, time.Now()))
				}
				onAir = true
				if err := record.event("on-air", slot, time.Now()); err != nil {
					return err
				}
				fmt.Fprintln(out, "Source accepted. Mic muted. Commands: unmute, mute, gain 0–200, status, stop.")
				if interruptedSlot > 0 {
					active, ok := broadcastSlotAt(program.segments, time.Since(program.clock.started))
					if ok && active.index == interruptedSlot {
						switch policy := program.segments[active.index-1]; policy.Recovery {
						case "skip":
							program.clock.recoverySkip = true
						case "fallback":
							program.clock.recoveryFallback = policy.RecoveryFallback
							program.startHybridFallback(ctx, out)
						default:
							program.startHybridFallback(ctx, out)
						}
					}
					interruptedSlot = 0
				}
				if len(program.segments) > 0 {
					fmt.Fprintln(out, "Program commands: rundown, cue NUMBER, take [NUMBER], crossfade NUMBER MILLISECONDS, cue-stop, bed-stop, music 0–100, duck 0–100, auto, fallback NUMBER, host, return, next.")
				}
			case line, open := <-commands:
				if !open || strings.TrimSpace(line) == "stop" {
					fmt.Fprintln(out, "Live source stopped.")
					return record.event("stopped", slot, time.Now())
				}
				if label := broadcastCommandEvent(line); label != "" {
					if err := record.event(label, slot, time.Now()); err != nil {
						return err
					}
				}
				wasRunning := !program.clock.started.IsZero()
				now := time.Now()
				handled := program.hybridCommand(ctx, mic, line, onAir, now, out)
				if !wasRunning && !program.clock.started.IsZero() {
					slot = program.clock.index
					if err := record.event("automation-start", slot, now); err != nil {
						return err
					}
					if err := record.event("cue", slot, now); err != nil {
						return err
					}
				}
				if !handled && !program.command(ctx, line, onAir, out) {
					if strings.TrimSpace(line) == "unmute" && !program.clock.started.IsZero() && !program.clock.hosting {
						fmt.Fprintln(out, "Use host at a live cue while the rundown is active.")
						continue
					}
					applyLiveMicCommand(mic, line, onAir, time.Since(started), out)
					if strings.TrimSpace(line) == "status" && len(program.segments) > 0 {
						program.status(out)
					}
				}
			case now := <-clock.C:
				if onAir {
					if now.Sub(time.Unix(0, attempt.writer.lastWrite.Load())) > 10*time.Second {
						attempt.writer.failed.Store(true)
						attempt.cancel()
						continue
					}
					running := !program.clock.started.IsZero()
					program.tickHybrid(ctx, mic, now, out)
					if running && program.clock.started.IsZero() {
						if err := record.event("rundown-complete", slot, now); err != nil {
							return err
						}
					}
					if open := !mic.muted.Load(); open != lastMicOpen {
						lastMicOpen = open
						label := "mic-muted"
						if open {
							label = "mic-open"
						}
						if err := record.event(label, program.clock.index, now); err != nil {
							return err
						}
					}
					if bed := program.mixer.bed.Load(); bed != lastBed && (bed == nil || bed.started.Load()) {
						lastBed = bed
						if bed != nil {
							if err := record.event("program-audio", bed.segment, now); err != nil {
								return err
							}
						}
					}
					if slot != program.clock.index {
						slot = program.clock.index
						if err := record.event("cue", slot, now); err != nil {
							return err
						}
					}
				}
			case err := <-program.cueDone:
				program.stopCue, program.cueDone = nil, nil
				if err != nil {
					fmt.Fprintln(out, err)
				} else {
					fmt.Fprintln(out, "Private cue finished.")
				}
			case err := <-program.bedDone:
				program.handleBedError(ctx, err, out)
			case err := <-result:
				attempt.result = nil
				reconnect := onAir && attempt.writer.failed.Load()
				attempt.stop()
				attempt, accepted, result = nil, nil, nil
				onAir, lastMicOpen = false, false
				mic.muted.Store(true)
				program.clock.hosting = false
				if ctx.Err() != nil {
					return record.event("interrupted", slot, time.Now())
				}
				if errLog := record.event("interrupted", slot, time.Now()); errLog != nil {
					return errors.Join(err, errLog)
				}
				if !reconnect || tries >= 2 {
					return err
				}
				// The rundown clock continues during the outage. Discard
				// interrupted audio and use fallback until the next cue.
				program.stopProgramAudio()
				if active, ok := broadcastSlotAt(program.segments, time.Since(program.clock.started)); ok {
					if program.segments[active.index-1].Recovery == "stop" {
						return errors.Join(err, record.event("recovery-stopped", active.index, time.Now()))
					}
					if active.index == program.clock.index {
						interruptedSlot = active.index
					}
				}
				tries++
				fmt.Fprintf(out, "Live source interrupted. Reconnect %d of 2 with mic muted.\n", tries)
				retry = time.After(time.Duration(tries) * time.Second)
			case <-retry:
				retry = nil
				attempt, err = startAttempt()
				if err != nil {
					if tries >= 2 {
						return errors.Join(err, record.event("reconnect-failed", slot, time.Now()))
					}
					tries++
					retry = time.After(time.Duration(tries) * time.Second)
					continue
				}
				accepted, result = attempt.accepted, attempt.result
			case <-ctx.Done():
				return record.event("stopped", slot, time.Now())
			}
		}
	})
}

func applyLiveMicCommand(mic *liveMicControls, command string, onAir bool, elapsed time.Duration, out io.Writer) {
	fields := strings.Fields(command)
	switch {
	case len(fields) == 1 && fields[0] == "mute":
		mic.muted.Store(true)
		fmt.Fprintln(out, "Mic muted.")
	case len(fields) == 1 && fields[0] == "unmute":
		if !onAir {
			fmt.Fprintln(out, "Waiting for source confirmation.")
			return
		}
		mic.muted.Store(false)
		fmt.Fprintln(out, "Mic live.")
	case len(fields) == 2 && fields[0] == "gain":
		gain, err := strconv.ParseInt(fields[1], 10, 64)
		if err == nil && gain >= 0 && gain <= 200 {
			mic.gain.Store(gain)
			fmt.Fprintf(out, "Mic gain %d%%.\n", gain)
			return
		}
		fmt.Fprintln(out, "Choose a gain from 0 to 200.")
	case len(fields) == 1 && fields[0] == "status":
		level := livePeakLabel(mic.peak.Load())
		fmt.Fprintf(out, "Source accepted: %t · mic muted: %t · gain %d%% · peak %s · elapsed %s\n",
			onAir, mic.muted.Load(), mic.gain.Load(), level, elapsed.Round(time.Second))
	default:
		fmt.Fprintln(out, "Commands: unmute, mute, gain 0–200, status, stop.")
	}
}

func livePeakLabel(peak int64) string {
	if peak > 0 {
		return fmt.Sprintf("%.1f dBFS", 20*math.Log10(float64(peak)/32768))
	}
	return "silent"
}

func streamLiveMic(ctx context.Context, ffmpeg string, captureArgs []string, mic *liveMicControls, mixer *liveProgramMixer, output io.Writer, record *broadcastRecording) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	capture := exec.CommandContext(ctx, ffmpeg, captureArgs...)
	capture.Env = broadcastEncoderEnvironment()
	pcm, err := capture.StdoutPipe()
	if err != nil {
		return err
	}
	title := ""
	if mixer != nil {
		title = mixer.publicTitle
	}
	args := []string{"-nostdin", "-loglevel", "error", "-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0"}
	args = append(args, broadcastTitleArgs(title)...)
	args = append(args, "-c:a", "libopus", "-b:a", "96k", "-vbr", "off", "-page_duration", "100000", "-flush_packets", "1", "-f", "ogg", "pipe:1")
	encode := exec.CommandContext(ctx, ffmpeg, args...)
	encode.Env = broadcastEncoderEnvironment()
	encode.Stdout = output
	sink, err := encode.StdinPipe()
	if err != nil {
		return err
	}
	defer sink.Close()
	if err := capture.Start(); err != nil {
		return fmt.Errorf("microphone capture could not start")
	}
	if err := encode.Start(); err != nil {
		cancel()
		_ = capture.Wait()
		return fmt.Errorf("live Opus encoder could not start")
	}
	encoder := make(chan error, 1)
	go func() {
		encoder <- encode.Wait()
		cancel()
	}()
	// 20 ms of PCM at a time gives mute and gain short response times.
	var program io.Writer = sink
	if record != nil {
		program = io.MultiWriter(sink, record)
	}
	pcmErr := pumpLivePCM(pcm, program, mic, mixer)
	_ = sink.Close()
	if !errors.Is(pcmErr, io.EOF) {
		cancel()
	}
	captureErr := capture.Wait()
	encodeErr := <-encoder
	if pcmErr != nil && !errors.Is(pcmErr, io.EOF) && !errors.Is(pcmErr, io.ErrClosedPipe) {
		return fmt.Errorf("write live program audio: %w", pcmErr)
	}
	if encodeErr != nil || captureErr != nil {
		return fmt.Errorf("live audio device, encoder, or source connection stopped")
	}
	return fmt.Errorf("microphone stopped producing audio")
}

func pumpLivePCM(in io.Reader, out io.Writer, mic *liveMicControls, mixer *liveProgramMixer) error {
	buf := make([]byte, livePCMBlockBytes)
	for {
		n, err := io.ReadFull(in, buf)
		n -= n % 4
		if n > 0 {
			mic.apply(buf[:n])
			if mixer != nil {
				mixer.mix(buf[:n], mic.peak.Load())
			}
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
		}
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return io.EOF
		}
		if err != nil {
			return err
		}
	}
}
