package podcast

import (
	"os"
	"testing"
	"time"
)

func TestPodloveXMLTranscriptSpeakerAndTiming(t *testing.T) {
	const content = `<pst:transcripts xmlns:pst="http://podlove.org/simple-transcripts" version="1.0">
	<pst:speech><pst:speaker>Host</pst:speaker><pst:item start="00:00:00.640" end="00:00:02.240">First cue.</pst:item></pst:speech>
	</pst:transcripts>`
	doc, err := parseTranscript(content, "application/xml")
	if err != nil || !doc.Timed || len(doc.Cues) != 1 || doc.Cues[0].Start != 640*time.Millisecond || doc.Cues[0].Speaker != "Host" {
		t.Fatalf("unexpected Podlove transcript: %+v, %v", doc, err)
	}
}

func TestFuenfFarbenPublishedPodloveTranscript(t *testing.T) {
	path := os.Getenv("DJ_TEST_PODLOVE_XML")
	if path == "" {
		t.Skip("set DJ_TEST_PODLOVE_XML to the publisher XML sample")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := parseTranscript(string(data), "application/podlove+xml")
	if err != nil || !doc.Timed || len(doc.Cues) < 100 || doc.Cues[0].Start != 640*time.Millisecond {
		t.Fatalf("expected first cue at 640ms and at least 100 cues, got %d: %v", len(doc.Cues), err)
	}
}
