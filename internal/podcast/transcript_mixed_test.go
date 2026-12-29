package podcast

import (
	"testing"
	"time"
)

func TestHTMLTranscriptPreservesMixedTiming(t *testing.T) {
	tr, err := parseTranscript(`<article><p data-start="2">Cue start</p><p>Editor’s context</p><p data-start="5">Next cue</p></article>`, "text/html")
	if err != nil || !tr.Timed || len(tr.Cues) != 3 {
		t.Fatalf("%+v %v", tr, err)
	}
	if tr.Cues[0].Start != 2*time.Second || !tr.Cues[1].Untimed || tr.CueEnd(0, 0) != 5*time.Second {
		t.Fatalf("%+v", tr)
	}
}
