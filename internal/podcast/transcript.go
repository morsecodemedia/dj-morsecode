package podcast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Cue struct {
	Start, End    time.Duration
	Text, Speaker string
	Untimed       bool `json:",omitempty"`
}

type Transcript struct {
	Timed bool
	Cues  []Cue
}

func (t Transcript) CueEnd(index int, fallback time.Duration) time.Duration {
	cue := t.Cues[index]
	if !t.Timed || cue.Untimed {
		return 0
	}
	if cue.End > cue.Start {
		return cue.End
	}
	for _, next := range t.Cues[index+1:] {
		if !next.Untimed && next.Start > cue.Start {
			return next.Start
		}
	}
	return fallback
}

func transcriptMediaType(kind string) string {
	switch kind = strings.ToLower(strings.TrimSpace(strings.SplitN(kind, ";", 2)[0])); kind {
	case "text/srt", "application/srt":
		return "application/x-subrip"
	case "text/webvtt":
		return "text/vtt"
	default:
		return kind
	}
}

func transcriptPriority(kind string) int {
	switch transcriptMediaType(kind) {
	case "text/vtt", "application/x-subrip", "application/srt", "application/ttml+xml":
		return 4
	case "application/json", "application/xml", "text/xml", "application/podlove+xml":
		return 3
	case "text/html", "text/markdown":
		return 2
	case "text/plain":
		return 1
	}
	return 0
}

var voiceTag = regexp.MustCompile(`(?i)<v(?:\.[^\s>]+)*[ \t]+([^>]+)>`)

var markup = regexp.MustCompile(`<[^>]*>`)

func TranscriptVersions(item source.MediaItem) []source.TranscriptLink {
	if item.Ref.Source.Kind != source.KindPodcast || item.TranscriptURL == "" {
		return nil
	}
	links := []source.TranscriptLink{{URL: item.TranscriptURL, Type: item.TranscriptType}}
	for _, link := range item.TranscriptAlternates {
		if link.URL != "" && transcriptPriority(link.Type) > 0 && !slices.Contains(links, link) {
			links = append(links, link)
		}
	}
	for _, link := range links {
		address, err := url.Parse(link.URL)
		if err != nil {
			continue
		}
		query := address.Query()
		switch query.Get("podlove_transcript") {
		case "webvtt", "json_podcastindex":
			query.Set("podlove_transcript", "xml")
			address.RawQuery = query.Encode()
			alternate := source.TranscriptLink{URL: address.String(), Type: "application/podlove+xml"}
			if !slices.ContainsFunc(links, func(item source.TranscriptLink) bool { return item.URL == alternate.URL }) {
				links = append(links, alternate)
			}
			return links
		}
	}
	return links
}

func ReadTranscript(ctx context.Context, item source.MediaItem) (Transcript, error) {
	data, _, err := ReadTranscriptVersion(ctx, item, 0)
	return data, err
}

func ReadTranscriptVersion(ctx context.Context, item source.MediaItem, start int) (Transcript, int, error) {
	links := TranscriptVersions(item)
	if start < 0 || start >= len(links) {
		return Transcript{}, 0, errors.New("no supported publisher transcript")
	}
	var firstErr error
	for i := range links {
		if ctx.Err() != nil {
			break
		}
		index := (start + i) % len(links)
		request, cancel := context.WithTimeout(ctx, 3*time.Second)
		data, err := readTranscriptLink(request, item.Ref.Source.URI, links[index])
		cancel()
		if err == nil {
			return data, index, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr == nil {
		firstErr = ctx.Err()
	}
	return Transcript{}, 0, firstErr
}

func readTranscriptLink(ctx context.Context, origin string, link source.TranscriptLink) (Transcript, error) {
	if transcriptPriority(link.Type) == 0 {
		return Transcript{}, errors.New("no supported publisher transcript")
	}
	data, _, err := get(ctx, link.URL, origin, 2<<20)
	if err != nil {
		return Transcript{}, err
	}
	result, err := parseTranscript(string(data), link.Type)
	if err != nil {
		return Transcript{}, err
	}
	if len(result.Cues) == 0 {
		return Transcript{}, errors.New("publisher transcript contains no readable cues")
	}
	return result, nil
}

var plainSpeaker = regexp.MustCompile(`^(?:[\pL][\pL\pM.'-]*)(?: [\pL][\pL\pM.'-]*){0,3}$`)

func parseTranscript(data, kind string) (Transcript, error) {
	kind = transcriptMediaType(kind)
	content := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.TrimPrefix(data, "\ufeff"))
	if kind == "text/markdown" {
		return parseMarkdownTranscript(content), nil
	}
	if kind == "application/podlove+xml" || kind == "application/xml" || kind == "text/xml" {
		return parsePodloveTranscript(content)
	}
	if kind == "application/ttml+xml" {
		return parseTTMLTranscript(content)
	}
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
				StartTime *float64
				EndTime   *float64
				Body      string
				Speaker   string
			}
		}
		if err := json.Unmarshal([]byte(content), &doc); err != nil {
			return Transcript{}, errors.New("invalid publisher transcript JSON")
		}
		for _, segment := range doc.Segments {
			if segment.StartTime == nil || *segment.StartTime < 0 || *segment.StartTime >= 1e8 || strings.TrimSpace(segment.Body) == "" {
				continue
			}
			cue := Cue{Start: time.Duration(*segment.StartTime * float64(time.Second)), Text: segment.Body, Speaker: strings.TrimSpace(segment.Speaker)}
			if segment.EndTime != nil && *segment.EndTime > *segment.StartTime && *segment.EndTime < 1e8 {
				cue.End = time.Duration(*segment.EndTime * float64(time.Second))
			}
			result.Cues = append(result.Cues, cue)
		}
	} else if result.Timed {
		var block []string
		for line := range strings.SplitSeq(content, "\n") {
			if strings.TrimSpace(line) == "" {
				if cue, ok := parseCaptionBlock(block, kind); ok {
					result.Cues = append(result.Cues, cue)
				}
				block = block[:0]
			} else {
				block = append(block, line)
			}
		}
		if cue, ok := parseCaptionBlock(block, kind); ok {
			result.Cues = append(result.Cues, cue)
		}
	} else {
		for _, line := range strings.Split(content, "\n") {
			if text := strings.TrimSpace(line); text != "" {
				speaker, dialogue, hasLabel := strings.Cut(text, ": ")
				if hasLabel && plainSpeaker.MatchString(speaker) && strings.TrimSpace(dialogue) != "" {
					result.Cues = append(result.Cues, Cue{Text: dialogue, Speaker: speaker})
				} else {
					result.Cues = append(result.Cues, Cue{Text: text})
				}
			}
		}
	}
	if result.Timed && !slices.ContainsFunc(result.Cues, func(c Cue) bool { return c.Untimed }) {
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

func parseCaptionBlock(lines []string, kind string) (Cue, bool) {
	if len(lines) == 0 {
		return Cue{}, false
	}
	first := strings.TrimSpace(lines[0])
	if kind == "text/vtt" && (first == "NOTE" || strings.HasPrefix(first, "NOTE ") || strings.HasPrefix(first, "NOTE\t") || first == "STYLE" || first == "REGION") {
		return Cue{}, false
	}
	for i, line := range lines {
		start, end, hasRange := strings.Cut(line, "-->")
		if !hasRange {
			continue
		}
		at, ok := parseCueTime(strings.TrimSpace(start))
		if !ok {
			return Cue{}, false
		}
		var until time.Duration
		if fields := strings.Fields(end); len(fields) > 0 {
			if parsed, valid := parseCueTime(fields[0]); valid && parsed > at {
				until = parsed
			}
		}
		content := strings.Join(lines[i+1:], " ")
		var speaker string
		if kind == "text/vtt" {
			if voice := voiceTag.FindStringSubmatch(content); len(voice) > 1 {
				speaker = strings.TrimSpace(html.UnescapeString(voice[1]))
			}
		}
		text := strings.TrimSpace(html.UnescapeString(markup.ReplaceAllString(content, "")))
		if kind == "application/x-subrip" {
			if name, body, found := strings.Cut(text, ": "); found && plainSpeaker.MatchString(name) && strings.TrimSpace(body) != "" {
				speaker = name
			}
		}
		return Cue{Start: at, End: until, Text: text, Speaker: speaker}, text != ""
	}
	return Cue{}, false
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

func ParseLocalTranscript(data, extension string) (Transcript, error) {
	switch extension {
	case ".txt":
		return parseTranscript(data, "text/plain")
	case ".srt":
		return parseTranscript(data, "application/x-subrip")
	case ".vtt":
		return parseTranscript(data, "text/vtt")
	case ".md", ".markdown":
		return parseTranscript(data, "text/markdown")
	default:
		return Transcript{}, fmt.Errorf("choose a local .txt, .srt, .vtt, or .md file")
	}
}
