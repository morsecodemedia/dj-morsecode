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
	"sync"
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

type liveBedFade struct {
	old                          *liveBed
	total, remaining, waitFrames int
}

type liveProgramMixer struct {
	mixLock      sync.Mutex
	fade         *liveBedFade
	publicTitle  string
	bed          atomic.Pointer[liveBed]
	musicPercent atomic.Int64
	duckPercent  atomic.Int64
	musicPeak    atomic.Int64
	duckTiming   atomic.Pointer[liveDuckTiming]

	// Only the PCM processing goroutine touches the envelope.
	envelope float64
	hold     int
}

func newLiveProgramMixer() *liveProgramMixer {
	m := &liveProgramMixer{envelope: 1}
	m.musicPercent.Store(70)
	m.duckPercent.Store(25)
	m.duckTiming.Store(&liveDuckTiming{liveSpeechPeak, 60, 240, 500})
	return m
}

func (m *liveProgramMixer) replaceBed(next *liveBed) {
	m.switchBed(next, 0)
}

func (m *liveProgramMixer) switchBed(next *liveBed, milliseconds int) {
	m.mixLock.Lock()
	defer m.mixLock.Unlock()
	m.finishFade()
	if old := m.bed.Swap(next); old != nil {
		if next != nil && milliseconds > 0 {
			frames := milliseconds * 48
			m.fade = &liveBedFade{old: old, total: frames, remaining: frames, waitFrames: 48000}
		} else {
			old.cancel()
		}
	}
}

func (m *liveProgramMixer) finishFade() {
	if m.fade != nil {
		m.fade.old.cancel()
		m.fade = nil
	}
}

func readBedFrame(bed *liveBed) ([]byte, bool) {
	if bed == nil {
		return nil, false
	}
	select {
	case frame, open := <-bed.frames:
		if len(frame) > 0 {
			bed.started.Store(true)
		}
		return frame, open
	default:
		return nil, true
	}
}

func (m *liveProgramMixer) mix(pcm []byte, micPeak int64) {
	m.mixLock.Lock()
	defer m.mixLock.Unlock()
	target := 1.0
	timing := m.duckTiming.Load()
	duck := m.duckPercent.Load()
	if duck == 100 {
		m.hold = 0
	} else {
		if micPeak >= int64(timing.threshold) {
			m.hold = (timing.hold + 19) / 20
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
		m.envelope = max(target, start-step*20/float64(timing.attack))
	} else {
		m.envelope = min(target, start+step*20/float64(timing.release))
	}
	bed := m.bed.Load()
	if bed == nil {
		m.musicPeak.Store(0)
		return
	}
	music, open := readBedFrame(bed)
	if !open {
		m.bed.CompareAndSwap(bed, nil)
		m.finishFade()
	}
	var previous []byte
	fade := m.fade
	if fade != nil {
		previous, _ = readBedFrame(fade.old)
	}
	n := min(len(pcm), max(len(music), len(previous))) / 4
	var peak int64
	volume := float64(m.musicPercent.Load()) / 100
	for frame := range n {
		gain := volume * (start + (m.envelope-start)*float64(frame+1)/float64(max(1, len(pcm)/4)))
		newGain := 1.0
		if fade != nil {
			newGain = 1 - float64(max(0, fade.remaining-frame))/float64(fade.total)
			if len(music) == 0 {
				newGain = 0
			}
		}
		for channel := range 2 {
			offset := frame*4 + channel*2
			var oldSample, newSample float64
			if offset+2 <= len(previous) {
				oldSample = float64(int16(binary.LittleEndian.Uint16(previous[offset:])))
			}
			if offset+2 <= len(music) {
				newSample = float64(int16(binary.LittleEndian.Uint16(music[offset:])))
			}
			sample := int64((newSample*newGain + oldSample*(1-newGain)) * gain)
			peak = max(peak, sample, -sample)
			sum := int64(int16(binary.LittleEndian.Uint16(pcm[offset:]))) + sample
			binary.LittleEndian.PutUint16(pcm[offset:], uint16(int16(min(32767, max(-32768, sum)))))
		}
	}
	if fade != nil {
		if len(music) > 0 {
			fade.remaining -= len(pcm) / 4
		} else {
			fade.waitFrames -= len(pcm) / 4
		}
		if fade.remaining <= 0 || fade.waitFrames <= 0 {
			m.finishFade()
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
	p.mixer.publicTitle = r.PublicTitle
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
	path, err := approvedBroadcastPath(segment, p.root)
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
	return p.takeWithFade(ctx, index, 0)
}

func (p *liveProgram) takeWithFade(ctx context.Context, index, milliseconds int) (broadcastSegment, error) {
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
	p.mixer.switchBed(bed, milliseconds)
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
		elapsed := time.Duration(0)
		for i, segment := range p.segments {
			end := elapsed + time.Duration(segment.Seconds)*time.Second
			active := ""
			if !p.clock.started.IsZero() && p.clock.index == i+1 {
				active = " · active"
			}
			fmt.Fprintf(out, "%d · %s–%s · %s · %q%s\n", i+1, elapsed, end, segment.Kind, segment.Title, active)
			elapsed = end
		}
		if len(p.segments) == 0 {
			fmt.Fprintln(out, "No rundown loaded.")
		}
	case "duck-config":
		if len(fields) == 1 {
			timing := p.mixer.duckTiming.Load()
			fmt.Fprintf(out, "Speech peak %d · attack %d ms · hold %d ms · release %d ms\n", timing.threshold, timing.attack, timing.hold, timing.release)
			break
		}
		timing, err := parseLiveDuckTiming(fields[1:])
		if err != nil {
			fmt.Fprintln(out, err)
		} else {
			p.mixer.duckTiming.Store(&timing)
			fmt.Fprintln(out, "Ducking timing updated.")
		}
	case "crossfade":
		if len(fields) != 3 || !onAir || !p.clock.started.IsZero() {
			fmt.Fprintln(out, "Use crossfade NUMBER MILLISECONDS while on air outside timed automation.")
			break
		}
		index, e1 := strconv.Atoi(fields[1])
		duration, e2 := strconv.Atoi(fields[2])
		if e1 != nil || e2 != nil || duration < 20 || duration > 2000 {
			fmt.Fprintln(out, "Choose a segment and fade of 20–2000 ms.")
			break
		}
		if p.mixer.bed.Load() == nil {
			fmt.Fprintln(out, "Take an approved segment before crossfading.")
			break
		}
		segment, err := p.takeWithFade(ctx, index, duration)
		if err != nil {
			fmt.Fprintln(out, err)
		} else {
			fmt.Fprintf(out, "Crossfading to %q over %d ms.\n", segment.Title, duration)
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
	_, err := approvedBroadcastPath(item, root)
	if err != nil {
		return err.Error()
	}
	return ""
}

func approvedBroadcastPath(item broadcastSegment, root string) (string, error) {
	switch {
	case !item.ApprovedForBroadcast:
		return "", fmt.Errorf("needs broadcast approval")
	case !filepath.IsLocal(item.File) || strings.Contains(item.File, ":"):
		return "", fmt.Errorf("requires a relative local media path")
	}
	base, err := filepath.Abs(root)
	if err == nil {
		base, err = filepath.EvalSymlinks(base)
	}
	if err != nil {
		return "", fmt.Errorf("local rundown directory is unavailable")
	}
	path, err := filepath.EvalSymlinks(filepath.Join(base, item.File))
	if err != nil {
		return "", fmt.Errorf("local media is missing or unreadable")
	}
	relative, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("local media resolves outside the rundown directory")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", fmt.Errorf("local media is missing or unreadable")
	}
	return path, nil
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

type liveDuckTiming struct{ threshold, attack, hold, release int }

func parseLiveDuckTiming(args []string) (liveDuckTiming, error) {
	if len(args) != 4 {
		return liveDuckTiming{}, fmt.Errorf("use duck-config PEAK ATTACK_MS HOLD_MS RELEASE_MS")
	}
	var values [4]int
	for i, arg := range args {
		value, err := strconv.Atoi(arg)
		if err != nil {
			return liveDuckTiming{}, fmt.Errorf("duck settings must be whole numbers")
		}
		values[i] = value
	}
	if values[0] < 1 || values[0] > 32768 || values[1] < 20 || values[1] > 5000 || values[2] < 20 || values[2] > 5000 || values[3] < 20 || values[3] > 5000 {
		return liveDuckTiming{}, fmt.Errorf("use peak 1–32768 and times 20–5000 ms")
	}
	return liveDuckTiming{values[0], values[1], values[2], values[3]}, nil
}
