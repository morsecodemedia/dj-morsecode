package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

func reviewBroadcastTemplate(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("use dj broadcast-template INPUT OUTPUT [--measure] [SEGMENT_NUMBERS...]")
	}
	template, err := readOfflineAuditFile[broadcastRundown](args[0], 256<<10)
	if err != nil {
		return err
	}
	measure := len(args) > 2 && args[2] == "--measure"
	order := args[2:]
	if measure {
		order = order[1:]
	}
	if len(order) > 0 {
		segments, err := orderBroadcastSegments(template.Segments, order)
		if err != nil {
			return err
		}
		template.Segments = segments
	}
	for i, segment := range template.Segments {
		if segment.Kind == "live" {
			continue
		}
		root := filepath.Dir(args[0])
		if issue := broadcastAudioIssue(segment, root); issue != "" {
			return fmt.Errorf("segment %d: %s", i+1, issue)
		}
		address, err := filepath.Abs(filepath.Join(root, segment.File))
		if err != nil {
			return err
		}
		if measure {
			duration, err := measureBroadcastAudio(ctx, address)
			if err != nil {
				return fmt.Errorf("segment %d: %w", i+1, err)
			}
			template.Segments[i].Seconds = duration
		}
		destination, err := filepath.Abs(filepath.Dir(args[1]))
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(destination, address)
		if err != nil || !filepath.IsLocal(relative) {
			return fmt.Errorf("save the template in a directory containing the referenced audio")
		}
		template.Segments[i].File = relative
	}
	if err := writeBroadcastRundown(template, filepath.Dir(args[1]), out); err != nil {
		return err
	}
	fmt.Fprintln(out, "Save the reviewed template as a new rundown?")
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	file, err := stateFile(args[1])
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return finishStateExport(file, encoder.Encode(template))
}

func orderBroadcastSegments(segments []broadcastSegment, order []string) ([]broadcastSegment, error) {
	if len(segments) != len(order) {
		return nil, fmt.Errorf("list every segment number exactly once")
	}
	next := make([]broadcastSegment, 0, len(segments))
	ranks := make([]int, 0, len(segments))
	for _, value := range order {
		index, err := strconv.Atoi(value)
		if err != nil || index < 1 || index > len(segments) || slices.Contains(ranks, index) {
			return nil, fmt.Errorf("list every segment number exactly once")
		}
		ranks = append(ranks, index)
		next = append(next, segments[index-1])
	}
	return next, nil
}

func measureBroadcastAudio(ctx context.Context, path string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe",
		"-format_whitelist", "wav,mp3,flac,aac,mov,ogg,matroska,webm,aiff",
		"-select_streams", "a:0", "-show_entries", "stream=duration:format=duration", "-of", "json", path)
	cmd.Env = broadcastEncoderEnvironment()
	data, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("could not measure local audio with ffprobe")
	}
	var info struct {
		Streams []struct{ Duration string }
		Format  struct{ Duration string }
	}
	if json.Unmarshal(data, &info) != nil || len(info.Streams) != 1 {
		return 0, fmt.Errorf("no first audio stream")
	}
	for _, value := range []string{info.Streams[0].Duration, info.Format.Duration} {
		seconds, err := strconv.ParseFloat(value, 64)
		if err == nil && seconds > 0 && seconds <= 86400 {
			return int(math.Ceil(seconds)), nil
		}
	}
	return 0, fmt.Errorf("audio duration is unavailable")
}
