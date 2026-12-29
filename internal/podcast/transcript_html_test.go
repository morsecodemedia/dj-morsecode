package podcast

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHTMLTranscriptDataStartAndDatetimeFixture(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("testdata", "synthetic-data-start.html"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseTranscript(string(content), "text/html")
	if err != nil || !got.Timed || len(got.Cues) != 2 || got.Cues[0].Start != 1250*time.Millisecond || got.Cues[1].Start != 4500*time.Millisecond {
		t.Fatalf("synthetic HTML fixture parse: %+v, %v", got, err)
	}
}

func TestHTMLTranscriptTimesAndSpeakers(t *testing.T) {
	doc := `<h2>Chapter title</h2>
		<cite>Presenter:</cite><time>0:01</time><p>One &amp; two.</p>
		<script>ignore</script>
		<cite>Guest</cite><time>1:02.5</time><p>Three<br>four.</p>`
	transcript, err := parseTranscript(doc, "text/html")
	if err != nil || !transcript.Timed || len(transcript.Cues) != 2 ||
		transcript.Cues[0] != (Cue{Start: time.Second, Text: "Presenter: One & two.", Speaker: "Presenter"}) ||
		transcript.Cues[1] != (Cue{Start: 62500 * time.Millisecond, Text: "Guest: Three four.", Speaker: "Guest"}) {
		t.Fatalf("unexpected HTML transcript: %+v, %v", transcript, err)
	}
	untimed, err := parseTranscript("<p>First</p><p>Second</p>", "text/html")
	if err != nil || untimed.Timed || len(untimed.Cues) != 2 {
		t.Fatalf("unexpected untimed transcript: %+v, %v", untimed, err)
	}
}

func TestHTMLTranscriptPublisherDurationsAndSpeakerAttributes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "synthetic-publisher-duration.html"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseTranscript(string(data), "text/html")
	if err != nil || !got.Timed || len(got.Cues) != 2 {
		t.Fatalf("cues=%+v, %v", got, err)
	}
	want := []Cue{
		{Start: 12500 * time.Millisecond, End: 17250 * time.Millisecond, Speaker: "Presenter", Text: "Presenter: Set the studio clock."},
		{Start: 18500 * time.Millisecond, End: 20 * time.Second, Speaker: "Mira", Text: "Mira: The clock is ready."},
	}
	for i, cue := range got.Cues {
		if cue != want[i] {
			t.Fatalf("cue %d = %+v", i, cue)
		}
	}
	untimed, err := parseTranscript(`<p><time datetime="2026-12-29">Publication date</time>Read the transcript.</p>`, "text/html")
	if err != nil || untimed.Timed {
		t.Fatalf("calendar date used as a media time: %+v %v", untimed, err)
	}
}
