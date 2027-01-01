package podcast

import (
	"regexp"
	"strings"
	"time"
)

// Changelog transcripts use bold speaker labels with occasional elapsed-time
// markers at the start of a speaker's turn.
var markdownTranscriptSpeaker = regexp.MustCompile(`^\*\*([^:*\n]{1,100}):\*\*\s*(.*)$`)
var markdownTranscriptTime = regexp.MustCompile(`^\\?\[(\d{1,3}:\d{2}(?::\d{2})?(?:\.\d{1,3})?)\\?\]\s+(.*)$`)

func parseMarkdownTranscript(content string) Transcript {
	var result Transcript
	var last time.Duration
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cue := Cue{Text: line, Untimed: true}
		if parts := markdownTranscriptSpeaker.FindStringSubmatch(line); len(parts) > 0 {
			cue.Speaker, cue.Text = strings.TrimSpace(parts[1]), parts[2]
			if stamp := markdownTranscriptTime.FindStringSubmatch(cue.Text); len(stamp) > 0 {
				if at, ok := parseCueTime(stamp[1]); ok && (!result.Timed || at >= last) {
					last, cue.Start, cue.Untimed = at, at, false
					cue.Text = stamp[2]
				}
			}
		}
		if cue.Text != "" {
			result.Cues = append(result.Cues, cue)
			result.Timed = result.Timed || !cue.Untimed
		}
	}
	return result
}
