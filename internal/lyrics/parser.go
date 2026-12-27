package lyrics

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

type Metadata struct {
	Title    string
	Artist   string
	Album    string
	Duration time.Duration
}

var (
	metadataPattern  = regexp.MustCompile(`^\[[a-zA-Z]+:.*\]$`)
	timestampPattern = regexp.MustCompile(`^\[(\d{1,4}:\d{2}(?:[.:]\d{1,3})?)\]`)
)

func Load(path string) ([]string, error) {

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return strings.Split(string(data), "\n"), nil
}

func IsMetadata(line string) bool {
	return metadataPattern.MatchString(line)
}

func IsLyric(line string) bool {
	times, text := splitTimedLine(line)
	return len(times) > 0 && text != ""
}

func IsLyricBreak(line string) bool {
	times, text := splitTimedLine(line)
	return len(times) > 0 && text == ""
}

func splitTimedLine(line string) ([]time.Duration, string) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	var times []time.Duration
	for {
		match := timestampPattern.FindStringSubmatch(line)
		if len(match) == 0 {
			break
		}
		at, err := ParseTimestamp(match[1])
		if err != nil {
			break
		}
		times = append(times, at)
		line = line[len(match[0]):]
	}
	return times, strings.TrimSpace(line)
}

func IsBlank(line string) bool {
	return strings.TrimSpace(line) == ""
}

func ParseMetadata(lines []string) Metadata {

	values := make(map[string]string)

	for _, line := range lines {

		if !IsMetadata(line) {
			continue
		}

		line = strings.TrimPrefix(line, "[")
		line = strings.TrimSuffix(line, "]")

		parts := strings.SplitN(line, ":", 2)

		if len(parts) != 2 {
			continue
		}

		values[parts[0]] = parts[1]
	}

	duration, err := ParseDuration(values["length"])

	if err != nil {
		duration = 0
	}

	return Metadata{
		Artist:   values["ar"],
		Title:    values["ti"],
		Album:    values["al"],
		Duration: duration,
	}
}

func ParseTimeline(lines []string) []music.Cue {
	var offset time.Duration
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if value, ok := strings.CutPrefix(strings.ToLower(line), "[offset:"); ok && strings.HasSuffix(value, "]") {
			if ms, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(value, "]")), 10, 32); err == nil {
				offset = time.Duration(ms) * time.Millisecond
			}
		}
	}
	var timeline []music.Cue
	for _, line := range lines {
		times, text := splitTimedLine(line)
		kind := music.CueLyric
		if text == "" {
			kind = music.CueBreak
		}
		for _, at := range times {
			// A positive LRC offset makes the cue appear earlier.
			timeline = append(timeline, music.Cue{Time: max(0, at-offset), Type: kind, Text: text})
		}
	}
	slices.SortStableFunc(timeline, func(a, b music.Cue) int {
		if a.Time < b.Time {
			return -1
		}
		if a.Time > b.Time {
			return 1
		}
		return 0
	})
	return timeline
}

func ParseTimestamp(value string) (time.Duration, error) {
	minute, rest, ok := strings.Cut(value, ":")
	sec, fraction, hasFraction := strings.Cut(strings.Replace(rest, ":", ".", 1), ".")
	if !ok || minute == "" || len(minute) > 4 || len(sec) != 2 || hasFraction && (fraction == "" || len(fraction) > 3) {
		return 0, fmt.Errorf("invalid timestamp: %s", value)
	}
	minutes, minErr := strconv.ParseUint(minute, 10, 16)
	seconds, secErr := strconv.ParseUint(sec, 10, 8)
	if minErr != nil || secErr != nil || seconds >= 60 {
		return 0, fmt.Errorf("invalid timestamp: %s", value)
	}
	var millis uint64
	if hasFraction {
		parsed, err := strconv.ParseUint(fraction+strings.Repeat("0", 3-len(fraction)), 10, 16)
		if err != nil {
			return 0, err
		}
		millis = parsed
	}
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second + time.Duration(millis)*time.Millisecond, nil
}

func ParseDuration(value string) (time.Duration, error) {

	parts := strings.Split(value, ":")

	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid duration: %s", value)
	}

	minutes, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, err
	}

	seconds, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, err
	}

	duration :=
		time.Duration(minutes)*time.Minute +
			time.Duration(seconds)*time.Second

	return duration, nil

}

func ParseLyrics(lines []string) string {
	var result []string
	for _, raw := range lines {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if IsMetadata(line) {
			continue
		}
		if times, text := splitTimedLine(line); len(times) > 0 {
			line = text
		}
		result = append(result, line)
	}
	return strings.TrimSpace(strings.Join(result, "\n"))
}
