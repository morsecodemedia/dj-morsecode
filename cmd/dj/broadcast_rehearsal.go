package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const rehearsalSampleRate = 48000
const rehearsalFrameSize = 4 // signed 16-bit stereo

func rehearseBroadcast(ctx context.Context, planPath, output string, out io.Writer) error {
	rundown, err := readOfflineAuditFile[broadcastRundown](planPath, 256<<10)
	if err != nil {
		return err
	}
	return renderBroadcastRundown(ctx, rundown, filepath.Dir(planPath), output, out)
}

func renderBroadcastRundown(ctx context.Context, rundown broadcastRundown, root, output string, out io.Writer) error {
	if err := writeBroadcastRundown(rundown, root, out); err != nil {
		return err
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("install ffmpeg to render a broadcast rehearsal")
	}
	// Keep generated WAVs comfortably below the format's 32-bit size limit.
	if rundown.SlotSeconds > 4*60*60 {
		return fmt.Errorf("rehearsal WAV is limited to four hours")
	}
	temp, err := os.CreateTemp(filepath.Dir(output), ".dj-rehearsal-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	defer temp.Close()
	size := uint32(rundown.SlotSeconds * rehearsalSampleRate * rehearsalFrameSize)
	if err := writeRehearsalWAVHeader(temp, size); err != nil {
		return err
	}
	for i, segment := range rundown.Segments {
		if err := ctx.Err(); err != nil {
			return err
		}
		length := int64(segment.Seconds * rehearsalSampleRate * rehearsalFrameSize)
		if segment.Kind == "live" {
			fmt.Fprintf(out, "Segment %d · reserving %d seconds of silence for live input\n", i+1, segment.Seconds)
			// The temporary output is a regular file. A hole represents
			// silent PCM without allocating a buffer for a long live slot.
			if _, err := temp.Seek(length, io.SeekCurrent); err != nil {
				return err
			}
		} else {
			path, err := approvedBroadcastPath(segment, root)
			if err != nil {
				return fmt.Errorf("segment %d: %w", i+1, err)
			}
			if err := renderRehearsalPCM(ctx, ffmpeg, path, segment.Seconds, temp, length); err != nil {
				return fmt.Errorf("segment %d: %w", i+1, err)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := temp.Truncate(44 + int64(size)); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	// Commit without replacing an existing file, even if another process
	// creates the destination during the render.
	if err := os.Link(temp.Name(), output); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Saved local rehearsal WAV.")
	return err
}

func renderRehearsalPCM(ctx context.Context, ffmpeg, path string, seconds int, dest io.Writer, length int64) error {
	file, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("local audio became unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second+30*time.Second)
	defer cancel()
	// Restrict ffmpeg to the local input file and stdout. A saved media
	// container must never turn a rehearsal into a network fetch.
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe",
		"-format_whitelist", "wav,mp3,flac,aac,mov,ogg,matroska,webm,aiff",
		"-i", file, "-map", "0:a:0", "-af", "apad",
		"-t", fmt.Sprint(seconds), "-ar", fmt.Sprint(rehearsalSampleRate), "-ac", "2", "-f", "s16le", "pipe:1")
	cmd.Env = broadcastEncoderEnvironment()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if _, err := io.CopyN(dest, stdout, length); err != nil {
		cancel()
		_ = cmd.Wait()
		return fmt.Errorf("could not render complete local audio")
	}
	// Drain a bounded extra byte to detect unexpected data without allowing
	// an invalid renderer to fill disk.
	extra, drainErr := io.CopyN(io.Discard, stdout, 1)
	if extra > 0 || drainErr != io.EOF {
		cancel()
		_ = cmd.Wait()
		return fmt.Errorf("renderer exceeded the planned segment length")
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("local audio render failed")
	}
	return nil
}

func writeRehearsalWAVHeader(out io.Writer, dataBytes uint32) error {
	var header [44]byte
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], dataBytes+36)
	copy(header[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1)
	binary.LittleEndian.PutUint16(header[22:24], 2)
	binary.LittleEndian.PutUint32(header[24:28], rehearsalSampleRate)
	binary.LittleEndian.PutUint32(header[28:32], rehearsalSampleRate*rehearsalFrameSize)
	binary.LittleEndian.PutUint16(header[32:34], rehearsalFrameSize)
	binary.LittleEndian.PutUint16(header[34:36], 16)
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], dataBytes)
	_, err := out.Write(header[:])
	return err
}
