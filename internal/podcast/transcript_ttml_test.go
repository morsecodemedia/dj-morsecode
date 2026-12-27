package podcast

import (
	"os"
	"testing"
	"time"
)

func TestTTMLTranscriptSpeakerAndOffsets(t *testing.T) {
	text := `<tt xmlns="http://www.w3.org/ns/ttml"
	xmlns:ttm="http://www.w3.org/ns/ttml#metadata" xmlns:ttp="http://www.w3.org/ns/ttml#parameter"
	ttp:timeBase="media" ttp:frameRate="25">
	<head><metadata><ttm:agent xml:id="host"><ttm:name>Host</ttm:name></ttm:agent></metadata></head>
	<body begin="1s"><div begin="500ms">
	<p begin="00:00:01:05" end="5s" ttm:agent="host">First <span>caption</span><br/>here.</p>
	<p begin="2s" end="4s">Second caption.</p>
	</div></body></tt>`
	transcript, err := parseTranscript(text, "application/ttml+xml")
	if err != nil {
		t.Fatal(err)
	}
	if !transcript.Timed || len(transcript.Cues) != 2 {
		t.Fatalf("unexpected transcript %#v", transcript)
	}
	if cue := transcript.Cues[0]; cue.Start != 2700*time.Millisecond || cue.Speaker != "Host" || cue.Text != "First caption here." {
		t.Fatalf("unexpected first cue %#v", cue)
	}
	if cue := transcript.Cues[1]; cue.Start != 3500*time.Millisecond {
		t.Fatalf("unexpected second cue %#v", cue)
	}
}

func TestBBCNewsLabsTTMLSample(t *testing.T) {
	path := os.Getenv("DJ_TEST_BBC_TTML")
	if path == "" {
		t.Skip("set DJ_TEST_BBC_TTML to the BBC News Labs example-output/test-premiere.xml sample")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	transcript, err := parseTranscript(string(data), "application/ttml+xml")
	if err != nil {
		t.Fatal(err)
	}
	if !transcript.Timed || len(transcript.Cues) < 10 || transcript.Cues[0].Start != 13020*time.Millisecond {
		t.Fatalf("unexpected BBC cue count or timing (%d cues)", len(transcript.Cues))
	}
}

func TestTTMLSequentialRangesAndParentBounds(t *testing.T) {
	data := `<tt xmlns="http://www.w3.org/ns/ttml"><body begin="1s"><div begin="1s" dur="10s" timeContainer="seq">
	<p dur="2s">First fixture</p><p begin="1s" end="4s" dur="5s">Second fixture</p><p dur="9s">Third fixture</p></div></body></tt>`
	got, err := parseTranscript(data, "application/ttml+xml")
	if err != nil || len(got.Cues) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	for i, want := range [][2]time.Duration{{2, 4}, {5, 8}, {8, 12}} {
		if got.Cues[i].Start != want[0]*time.Second || got.Cues[i].End != want[1]*time.Second {
			t.Fatalf("cue %d: %+v", i, got.Cues[i])
		}
	}
}
