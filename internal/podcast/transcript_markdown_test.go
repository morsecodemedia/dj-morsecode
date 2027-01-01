package podcast

import (
	"testing"
	"time"
)

func TestChangelogMarkdownTranscriptKeepsSpeakerAndSparseAnchors(t *testing.T) {
	// Original fixture following the public Changelog transcript format:
	// https://github.com/thechangelog/transcripts/blob/master/backstage/backstage-21.md
	data := `**Host:** Before the first timestamp.

**Guest:** \[01:15\] The first timed paragraph.

**Host:** Untimed reply.

**Guest:** \[01:05\] A conflicting earlier marker.

**Host:** \[01:30\] The last timed paragraph.`
	result, err := ParseLocalTranscript(data, ".md")
	if err != nil || !result.Timed || len(result.Cues) != 5 || result.Cues[1].Start != 75*time.Second ||
		result.Cues[4].Start != 90*time.Second || result.Cues[1].Speaker != "Guest" || result.Cues[1].Text != "The first timed paragraph." ||
		!result.Cues[0].Untimed || !result.Cues[2].Untimed || !result.Cues[3].Untimed {
		t.Fatalf("unexpected transcript: %+v, %v", result, err)
	}
}
