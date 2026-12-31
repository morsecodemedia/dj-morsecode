package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	livePCMBlockBytes  = 3840 // 20 ms of 48 kHz stereo s16le
	liveSpeechPeak     = 260  // approximately -42 dBFS after mic gain
	liveDuckHoldBlocks = 12
)

type liveBed struct {
	segment int
	started atomic.Bool
	title   string
	frames  chan []byte
	cancel  context.CancelFunc
}

type liveProgramMixer struct {
	bed          atomic.Pointer[liveBed]
	musicPercent atomic.Int64
	duckPercent  atomic.Int64
	musicPeak    atomic.Int64

	// Only the PCM processing goroutine touches the envelope.
	envelope float64
	hold     int
}

func newLiveProgramMixer() *liveProgramMixer {
	m := &liveProgramMixer{envelope: 1}
	m.musicPercent.Store(70)
	m.duckPercent.Store(25)
	return m
}

func (m *liveProgramMixer) replaceBed(next *liveBed) {
	if old := m.bed.Swap(next); old != nil {
		old.cancel()
	}
}

func (m *liveProgramMixer) mix(pcm []byte, micPeak int64) {
	target := 1.0
	duck := m.duckPercent.Load()
	if duck == 100 {
		m.hold = 0
	} else {
		if micPeak >= liveSpeechPeak {
			m.hold = liveDuckHoldBlocks
		}
		if m.hold > 0 {
			target = float64(duck) / 100
			m.hold--
		}
	}
	// Attack in roughly 60 ms and release in roughly 500 ms. Interpolate
	// within each block to avoid an abrupt level step on the music bed.
	start := m.envelope
	step := float64(len(pcm)) / livePCMBlockBytes
	if target < start {
		m.envelope = max(target, start-step/3)
	} else {
		m.envelope = min(target, start+step/25)
	}
	bed := m.bed.Load()
	if bed == nil {
		m.musicPeak.Store(0)
		return
	}
	var music []byte
	select {
	case frame, ok := <-bed.frames:
		if !ok {
			m.bed.CompareAndSwap(bed, nil)
		}
		music = frame
		if len(frame) > 0 {
			bed.started.Store(true)
		}
	default:
	}
	n := min(len(pcm), len(music)) / 4
	var peak int64
	volume := float64(m.musicPercent.Load()) / 100
	for frame := range n {
		gain := volume * (start + (m.envelope-start)*float64(frame+1)/float64(max(1, len(pcm)/4)))
		for channel := range 2 {
			offset := frame*4 + channel*2
			sample := int64(float64(int16(binary.LittleEndian.Uint16(music[offset:]))) * gain)
			peak = max(peak, sample, -sample)
			sum := int64(int16(binary.LittleEndian.Uint16(pcm[offset:]))) + sample
			binary.LittleEndian.PutUint16(pcm[offset:], uint16(int16(min(32767, max(-32768, sum)))))
		}
	}
	m.musicPeak.Store(peak)
}

type liveProgram struct {
	clock                  broadcastRunClock
	bedDone                <-chan error
	bedIndex               int
	mixer                  *liveProgramMixer
	root, recordPath       string
	segments               []broadcastSegment
	cueDevice, mpv, ffmpeg string
	cued                   int
	stopCue                context.CancelFunc
	cueDone                <-chan error
}

func newLiveProgram(ctx context.Context, args []string) (*liveProgram, error) {
	p := &liveProgram{mixer: newLiveProgramMixer()}
	var rundown string
	for len(args) > 0 {
		if len(args) < 2 {
			return nil, fmt.Errorf("use --rundown FILE.json, --cue-device MPV_DEVICE, or --record OUTPUT.wav")
		}
		switch {
		case args[0] == "--record" && p.recordPath == "" && args[1] != "":
			p.recordPath = args[1]
		case args[0] == "--rundown" && rundown == "":
			rundown = args[1]
		case args[0] == "--cue-device" && p.cueDevice == "":
			p.cueDevice = args[1]
			if p.cueDevice == "" || p.cueDevice == "auto" || strings.ContainsAny(p.cueDevice, "\r\n") {
				return nil, fmt.Errorf("choose an explicit private mpv audio device")
			}
		default:
			return nil, fmt.Errorf("use --rundown FILE.json, --cue-device MPV_DEVICE, or --record OUTPUT.wav")
		}
		args = args[2:]
	}
	if rundown == "" {
		if p.cueDevice != "" {
			return nil, fmt.Errorf("private cueing requires a rundown")
		}
		return p, nil
	}
	r, err := readOfflineAuditFile[broadcastRundown](rundown, 256<<10)
	if err != nil {
		return nil, err
	}
	p.root = filepath.Dir(rundown)
	if err := writeBroadcastRundown(r, p.root, io.Discard); err != nil {
		return nil, err
	}
	p.segments = r.Segments
	if p.cueDevice != "" {
		p.mpv, err = exec.LookPath("mpv")
		if err != nil {
			return nil, fmt.Errorf("install mpv for private cueing")
		}
		check, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		list := exec.CommandContext(check, p.mpv, "--no-config", "--audio-device=help")
		list.Env = broadcastEncoderEnvironment()
		devices, err := list.Output()
		if err != nil || !hasPrivateCueDevice(string(devices), p.cueDevice) {
			return nil, fmt.Errorf("private monitor device unavailable; list device IDs with mpv --audio-device=help")
		}
	}
	return p, nil
}

func hasPrivateCueDevice(list, device string) bool {
	for _, line := range strings.Split(list, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "'"+device+"' ") {
			return true
		}
	}
	return false
}

func (p *liveProgram) audioSegment(index int) (broadcastSegment, string, error) {
	if index < 1 || index > len(p.segments) {
		return broadcastSegment{}, "", fmt.Errorf("choose an audio segment from rundown")
	}
	segment := p.segments[index-1]
	if segment.Kind == "live" || broadcastAudioIssue(segment, p.root) != "" {
		return broadcastSegment{}, "", fmt.Errorf("segment %d is not approved local audio or is unavailable", index)
	}
	path, err := filepath.Abs(filepath.Join(p.root, segment.File))
	return segment, path, err
}

func liveDecodeCommand(ctx context.Context, ffmpeg, path string, duration int) *exec.Cmd {
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error",
		"-protocol_whitelist", "file,pipe", "-format_whitelist", "wav,mp3,flac,aac,mov,ogg,matroska,webm,aiff",
		"-i", path, "-map", "0:a:0", "-t", strconv.Itoa(duration),
		"-ar", "48000", "-ac", "2", "-f", "s16le", "pipe:1")
	cmd.Env = broadcastEncoderEnvironment()
	return cmd
}

func (p *liveProgram) cue(ctx context.Context, index int) (broadcastSegment, error) {
	if p.mpv == "" {
		return broadcastSegment{}, fmt.Errorf("private cueing requires --cue-device MPV_DEVICE")
	}
	segment, path, err := p.audioSegment(index)
	if err != nil {
		return segment, err
	}
	p.endCue()
	ctx, cancel := context.WithCancel(ctx)
	decoder := liveDecodeCommand(ctx, p.ffmpeg, path, segment.Seconds)
	pcm, err := decoder.StdoutPipe()
	if err != nil {
		cancel()
		return segment, err
	}
	monitor := exec.CommandContext(ctx, p.mpv, "--no-config", "--no-terminal", "--no-video",
		"--audio-device="+p.cueDevice, "--audio-fallback-to-null=no", "--demuxer=rawaudio", "--demuxer-rawaudio-rate=48000",
		"--demuxer-rawaudio-channels=stereo", "--demuxer-rawaudio-format=s16le", "--", "-")
	monitor.Env = broadcastEncoderEnvironment()
	monitor.Stdin = pcm
	if err := decoder.Start(); err != nil {
		cancel()
		_ = pcm.Close()
		return segment, fmt.Errorf("private cue decoder could not start")
	}
	if err := monitor.Start(); err != nil {
		cancel()
		_ = decoder.Wait()
		return segment, fmt.Errorf("private monitor could not start")
	}
	done := make(chan error, 1)
	p.cued, p.stopCue, p.cueDone = index, cancel, done
	go func() {
		monitorErr := monitor.Wait()
		_ = pcm.Close()
		if monitorErr != nil {
			cancel()
		}
		decodeErr := decoder.Wait()
		if monitorErr != nil || decodeErr != nil {
			done <- fmt.Errorf("private cue ended early. Check the monitor device and local file")
		} else {
			done <- nil
		}
		cancel()
	}()
	return segment, nil
}

func (p *liveProgram) endCue() {
	if p.stopCue != nil {
		p.stopCue()
		<-p.cueDone
		p.stopCue, p.cueDone = nil, nil
	}
}

func (p *liveProgram) take(ctx context.Context, index int) (broadcastSegment, error) {
	segment, path, err := p.audioSegment(index)
	if err != nil {
		return segment, err
	}
	ctx, cancel := context.WithCancel(ctx)
	decoder := liveDecodeCommand(ctx, p.ffmpeg, path, segment.Seconds)
	pcm, err := decoder.StdoutPipe()
	if err != nil {
		cancel()
		return segment, err
	}
	if err := decoder.Start(); err != nil {
		cancel()
		_ = pcm.Close()
		return segment, fmt.Errorf("program audio decoder could not start")
	}
	if p.cued == index {
		p.endCue()
		p.cued = 0
	}
	bed := &liveBed{segment: index, title: segment.Title, frames: make(chan []byte, 12), cancel: cancel}
	done := make(chan error, 1)
	p.bedDone, p.bedIndex = done, index
	p.mixer.replaceBed(bed)
	go func() {
		defer close(bed.frames)
		defer cancel()
		defer func() {
			err := decoder.Wait()
			if err != nil && ctx.Err() == nil {
				done <- fmt.Errorf("program audio ended early; check the local file")
			} else {
				done <- nil
			}
		}()
		for {
			frame := make([]byte, livePCMBlockBytes)
			n, err := io.ReadFull(pcm, frame)
			if n >= 4 {
				select {
				case bed.frames <- frame[:n-n%4]:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return segment, nil
}

func (p *liveProgram) command(ctx context.Context, command string, onAir bool, out io.Writer) bool {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "rundown":
		for i, segment := range p.segments {
			fmt.Fprintf(out, "%d · %s · %q\n", i+1, segment.Kind, segment.Title)
		}
		if len(p.segments) == 0 {
			fmt.Fprintln(out, "No rundown loaded.")
		}
	case "cue", "take":
		index := p.cued
		var err error
		if len(fields) == 2 {
			index, err = strconv.Atoi(fields[1])
		} else if len(fields) != 1 || fields[0] == "cue" {
			err = errors.New("choose a rundown segment number")
		}
		if err != nil || index == 0 {
			fmt.Fprintf(out, "Use %s NUMBER. Enter rundown to list segments.\n", fields[0])
			return true
		}
		var segment broadcastSegment
		if fields[0] == "cue" {
			segment, err = p.cue(ctx, index)
		} else if !onAir {
			err = fmt.Errorf("waiting for source confirmation")
		} else {
			segment, err = p.take(ctx, index)
		}
		if err != nil {
			fmt.Fprintln(out, err)
		} else if fields[0] == "cue" {
			fmt.Fprintf(out, "Private cue: %q.\n", segment.Title)
		} else {
			fmt.Fprintf(out, "On program: %q.\n", segment.Title)
		}
	case "cue-stop":
		p.endCue()
		p.cued = 0
		fmt.Fprintln(out, "Private cue stopped.")
	case "bed-stop":
		p.stopProgramAudio()
		fmt.Fprintln(out, "Program music stopped.")
	case "music", "duck":
		if len(fields) != 2 {
			fmt.Fprintf(out, "Use %s 0–100.\n", fields[0])
			return true
		}
		n, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || n < 0 || n > 100 {
			fmt.Fprintf(out, "Use %s 0–100.\n", fields[0])
			return true
		}
		if fields[0] == "music" {
			p.mixer.musicPercent.Store(n)
			fmt.Fprintf(out, "Program music level %d%%.\n", n)
		} else {
			p.mixer.duckPercent.Store(n)
			fmt.Fprintf(out, "Music level during speech: %d%% of the program music level.\n", n)
		}
	default:
		return false
	}
	return true
}

func (p *liveProgram) status(out io.Writer) {
	title := "silent"
	if bed := p.mixer.bed.Load(); bed != nil {
		title = bed.title
	}
	fmt.Fprintf(out, "Program music: %q · music: %d%% · speech duck level: %d%% · music peak: %s\n",
		title, p.mixer.musicPercent.Load(), p.mixer.duckPercent.Load(), livePeakLabel(p.mixer.musicPeak.Load()))
}

func broadcastAudioIssue(item broadcastSegment, root string) string {
	switch {
	case !item.ApprovedForBroadcast:
		return "needs broadcast approval"
	case !filepath.IsLocal(item.File) || strings.Contains(item.File, ":"):
		return "requires a relative local media path"
	}
	info, err := os.Stat(filepath.Join(root, item.File))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "local media is missing or unreadable"
	}
	return ""
}

func (p *liveProgram) handleBedError(ctx context.Context, err error, out io.Writer) {
	p.bedDone = nil
	if err == nil {
		return
	}
	fmt.Fprintln(out, err)
	if p.clock.started.IsZero() || p.clock.hosting {
		return
	}
	if p.bedIndex == p.clock.fallback || p.bedIndex == p.clock.recoveryFallback {
		p.clock.fallback, p.clock.recoveryFallback = 0, 0
		p.stopProgramAudio()
		fmt.Fprintln(out, "Fallback disabled after a decoder failure.")
		return
	}
	p.startHybridFallback(ctx, out)
}
