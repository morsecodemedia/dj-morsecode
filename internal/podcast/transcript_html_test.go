package podcast

import (
	"testing"
	"time"
)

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
