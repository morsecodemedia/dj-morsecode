package podcast

import (
	"testing"
	"time"
)

func TestPublisherVTTKeepsExplicitCueEnd(t *testing.T) {
	text := "WEBVTT\n\n00:00:01.200 --> 00:00:03.500 align:start\n<v Host>A cue with its own end.\n\n00:00:09.000 --> 00:00:10.000\nNext cue.\n"
	got, err := parseTranscript(text, "text/vtt")
	if err != nil || len(got.Cues) != 2 || got.Cues[0].Start != 1200*time.Millisecond ||
		got.Cues[0].End != 3500*time.Millisecond || got.Cues[0].Speaker != "Host" {
		t.Fatalf("transcript %+v: %v", got, err)
	}
}

func TestPodcastJSONUsesPublisherEndAndSkipsUntimedSegments(t *testing.T) {
	payload := `{"version":"1.0.0","segments":[
	{"speaker":"Fixture host","startTime":1.2,"endTime":2.7,"body":"First cue"},
	{"speaker":"Fixture guest","startTime":3.5,"endTime":2,"body":"Open end"},
	{"speaker":"Fixture guest","body":"Untimed text"}
	]}`
	got, err := parseTranscript(payload, "application/json")
	if err != nil || len(got.Cues) != 2 || got.Cues[0].End != 2700*time.Millisecond || got.Cues[1].End != 0 {
		t.Fatalf("%+v: %v", got, err)
	}
}
