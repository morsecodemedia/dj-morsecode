package podcast

import (
	"testing"
	"time"
)

func TestPublisherCaptionAliasesAndSpeakers(t *testing.T) {
	srt := "1\r\n00:00:00,500 --> 00:00:02,000\r\nMira: Check the studio clock.\r\n \t\r\n2\r\n00:00:03,000 --> 00:00:05,000\r\nLev: Ready.\r\n"
	transcript, err := parseTranscript(srt, "text/srt; charset=utf-8")
	if err != nil || len(transcript.Cues) != 2 {
		t.Fatalf("SRT=%+v, %v", transcript, err)
	}
	if first := transcript.Cues[0]; first.Speaker != "Mira" || first.Start != 500*time.Millisecond || first.End != 2*time.Second {
		t.Fatalf("SRT cue=%+v", first)
	}
	vtt := "WEBVTT\n\nNOTE\tPublisher context\n00:01.000 --> 00:02.000\nIgnore this block.\n\nNOTE-ID\n00:03.000 --> 00:04.000 align:start\n<v Lev>Ready.\n"
	transcript, err = parseTranscript(vtt, "text/webvtt")
	if err != nil || len(transcript.Cues) != 1 || transcript.Cues[0].Speaker != "Lev" || transcript.Cues[0].Start != 3*time.Second {
		t.Fatalf("WebVTT=%+v, %v", transcript, err)
	}
}
