package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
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
	if len(args) != 2 {
		return fmt.Errorf("use dj broadcast-live DESTINATION.json MICROPHONE")
	}
	destination, address, err := readBroadcastDestination(args[0])
	if err != nil {
		return err
	}
	captureArgs, err := micCaptureArgs(args[1])
	if err != nil {
		return err
	}
	password := os.Getenv(broadcastPasswordEnv)
	if password == "" || len(password) > 4096 {
		return fmt.Errorf("set %s before going live", broadcastPasswordEnv)
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("install ffmpeg with a microphone input and libopus")
	}
	input := bufio.NewScanner(in)
	fmt.Fprintf(out, "Connect the muted microphone to %s%s? Enter yes to continue.\n", address.Host, address.EscapedPath())
	if !input.Scan() {
		return input.Err()
	}
	if !strings.EqualFold(strings.TrimSpace(input.Text()), "yes") {
		return nil
	}
	return withBroadcastMount(address, func() error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		source, err := openBroadcastSource(ctx, address, destination.Username, password, -1)
		if err != nil {
			return err
		}
		defer source.close()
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
		accepted := make(chan error, 1)
		if source.status == http.StatusContinue {
			go func() {
				_ = source.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
				reply, err := http.ReadResponse(source.reader, source.request)
				if err != nil || reply.StatusCode < 200 || reply.StatusCode >= 300 {
					accepted <- fmt.Errorf("broadcast server did not confirm the live source")
					return
				}
				_ = source.conn.SetReadDeadline(time.Time{})
				accepted <- nil
			}()
		} else {
			accepted <- nil
		}
		result := make(chan error, 1)
		go func() { result <- streamLiveMic(ctx, ffmpeg, captureArgs, mic, deadlineBroadcastWriter{source.conn}) }()
		started := time.Now()
		onAir := false
		for {
			select {
			case err := <-accepted:
				if err != nil {
					cancel()
					<-result
					return err
				}
				onAir = true
				fmt.Fprintln(out, "Source accepted. Mic muted. Commands: unmute, mute, gain 0–200, status, stop.")
			case command, open := <-commands:
				if !open || strings.TrimSpace(command) == "stop" {
					cancel()
					<-result
					fmt.Fprintln(out, "Live source stopped.")
					return nil
				}
				applyLiveMicCommand(mic, command, onAir, time.Since(started), out)
			case err := <-result:
				if ctx.Err() != nil {
					return nil
				}
				return err
			case <-ctx.Done():
				<-result
				return nil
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
		level := "silent"
		if peak := mic.peak.Load(); peak > 0 {
			level = fmt.Sprintf("%.1f dBFS", 20*math.Log10(float64(peak)/32768))
		}
		fmt.Fprintf(out, "Source accepted: %t · mic muted: %t · gain %d%% · peak %s · elapsed %s\n",
			onAir, mic.muted.Load(), mic.gain.Load(), level, elapsed.Round(time.Second))
	default:
		fmt.Fprintln(out, "Commands: unmute, mute, gain 0–200, status, stop.")
	}
}

func streamLiveMic(ctx context.Context, ffmpeg string, captureArgs []string, mic *liveMicControls, output io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	capture := exec.CommandContext(ctx, ffmpeg, captureArgs...)
	capture.Env = broadcastEncoderEnvironment()
	pcm, err := capture.StdoutPipe()
	if err != nil {
		return err
	}
	encode := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error",
		"-f", "s16le", "-ar", "48000", "-ac", "2", "-i", "pipe:0", "-map_metadata", "-1",
		"-c:a", "libopus", "-b:a", "96k", "-vbr", "off", "-page_duration", "100000", "-flush_packets", "1", "-f", "ogg", "pipe:1")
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
	pcmErr := pumpLivePCM(pcm, sink, mic)
	_ = sink.Close()
	if !errors.Is(pcmErr, io.EOF) {
		cancel()
	}
	captureErr := capture.Wait()
	if err := <-encoder; err != nil || captureErr != nil {
		return fmt.Errorf("live audio device, encoder, or source connection stopped")
	}
	return fmt.Errorf("microphone stopped producing audio")
}

func pumpLivePCM(in io.Reader, out io.Writer, mic *liveMicControls) error {
	buf := make([]byte, 3840)
	for {
		n, err := io.ReadFull(in, buf)
		n -= n % 4
		if n > 0 {
			mic.apply(buf[:n])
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
