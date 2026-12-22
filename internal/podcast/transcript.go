package podcast

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Cue struct {
	Start time.Duration
	Text  string
}

type Transcript struct {
	Timed bool
	Cues  []Cue
}

func transcriptPriority(kind string) int {
	switch kind {
	case "text/vtt", "application/x-subrip", "application/srt":
		return 4
	case "application/json":
		return 3
	case "text/html":
		return 2
	case "text/plain":
		return 1
	}
	return 0
}

var markup = regexp.MustCompile(`<[^>]*>`)

func ReadTranscript(ctx context.Context, item source.MediaItem) (Transcript, error) {
	if item.Ref.Source.Kind != source.KindPodcast || transcriptPriority(item.TranscriptType) == 0 {
		return Transcript{}, errors.New("no supported publisher transcript")
	}
	data, _, err := get(ctx, item.TranscriptURL, item.Ref.Source.URI, 2<<20)
	if err != nil {
		return Transcript{}, err
	}
	result, err := parseTranscript(string(data), item.TranscriptType)
	if err != nil {
		return Transcript{}, err
	}
	if len(result.Cues) == 0 {
		return Transcript{}, errors.New("publisher transcript contains no readable cues")
	}
	return result, nil
}

func parseTranscript(data, kind string) (Transcript, error) {
	content := strings.ReplaceAll(strings.TrimPrefix(data, "\ufeff"), "\r\n", "\n")
	result := Transcript{Timed: kind != "text/plain"}
	if kind == "text/html" {
		var err error
		result, err = parseHTMLTranscript(content)
		if err != nil {
			return Transcript{}, err
		}
	} else if kind == "application/json" {
		var doc struct {
			Segments []struct {
				StartTime float64
				Body      string
			}
		}
		if err := json.Unmarshal([]byte(content), &doc); err != nil {
			return Transcript{}, errors.New("invalid publisher transcript JSON")
		}
		for _, segment := range doc.Segments {
			if segment.StartTime >= 0 && segment.StartTime < 1e8 && strings.TrimSpace(segment.Body) != "" {
				result.Cues = append(result.Cues, Cue{Start: time.Duration(segment.StartTime * float64(time.Second)), Text: segment.Body})
			}
		}
	} else if result.Timed {
		for _, block := range strings.Split(content, "\n\n") {
			if strings.HasPrefix(strings.TrimSpace(block), "NOTE") {
				continue
			}
			lines := strings.Split(block, "\n")
			for i, line := range lines {
				start, _, ok := strings.Cut(line, "-->")
				if !ok {
					continue
				}
				at, ok := parseCueTime(strings.TrimSpace(start))
				text := strings.TrimSpace(html.UnescapeString(markup.ReplaceAllString(strings.Join(lines[i+1:], " "), "")))
				if ok && text != "" {
					result.Cues = append(result.Cues, Cue{Start: at, Text: text})
				}
				break
			}
		}
	} else {
		for _, line := range strings.Split(content, "\n") {
			if text := strings.TrimSpace(line); text != "" {
				result.Cues = append(result.Cues, Cue{Text: text})
			}
		}
	}
	if result.Timed {
		slices.SortStableFunc(result.Cues, func(a, b Cue) int {
			if a.Start < b.Start {
				return -1
			}
			if a.Start > b.Start {
				return 1
			}
			return 0
		})
	}
	return result, nil
}

func parseCueTime(value string) (time.Duration, bool) {
	parts := strings.Split(strings.ReplaceAll(value, ",", "."), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var total float64
	for i, part := range parts {
		number, err := strconv.ParseFloat(part, 64)
		if err != nil || !(number >= 0 && number < 1e6) || (i > 0 && number >= 60) {
			return 0, false
		}
		total = total*60 + number
	}
	if total >= 1e8 {
		return 0, false
	}
	return time.Duration(total * float64(time.Second)), true
}
