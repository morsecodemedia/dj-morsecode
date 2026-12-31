package podcast

import (
	"testing"
	"time"
)

func TestPodlovePublisherHTMLShortcode(t *testing.T) {
	// Synthetic dialogue in the deployed Forschergeist Podlove shortcode structure:
	// https://forschergeist.de/podcast/fg066-klimaneutralitaet/
	const page = `<article><p>Episode notes outside the transcript.</p><details>
		<div class="ts-group"><div class="ts-text">
		<div class="ts-speaker">Morgan</div><div class="ts-content">
		<!-- <span class="ts-time">0:03</span> --><span class="ts-line">Welcome <i>back</i>.</span>
		<span class="ts-line">Here is the update.</span></div></div></div>
		<div class="ts-group"><div class="ts-text">
		<div class="ts-speaker">Riley</div><div class="ts-content">
		<span class="ts-time">0:15</span><span class="ts-line">Thanks for having me.</span>
		</div></div></div></details></article>`
	got, err := parseTranscript(page, "text/html")
	if err != nil || !got.Timed || len(got.Cues) != 3 {
		t.Fatalf("parsed transcript = %+v, %v", got, err)
	}
	first, second, third := got.Cues[0], got.Cues[1], got.Cues[2]
	if first != (Cue{Text: "Welcome back.", Speaker: "Morgan", Untimed: true}) ||
		second != (Cue{Text: "Here is the update.", Speaker: "Morgan", Untimed: true}) ||
		third != (Cue{Text: "Thanks for having me.", Speaker: "Riley", Start: 15 * time.Second}) {
		t.Fatalf("unexpected cues: %+v", got.Cues)
	}
}
