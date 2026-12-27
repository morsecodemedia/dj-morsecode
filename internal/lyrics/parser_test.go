package lyrics

import (
	"strings"
	"testing"
	"time"
)

func TestParseTimelineBroadcastLRCVariants(t *testing.T) {
	song := FromString("\ufeff[ar:Fixture]\n[offset:+250]\n[00:12.345][00:02.5]A test line\n[00:04]\n[00:03:75]Another fixture")
	if len(song.Timeline) != 4 ||
		song.Timeline[0].Time != 2250*time.Millisecond ||
		song.Timeline[1].Time != 3500*time.Millisecond ||
		song.Timeline[2].Time != 3750*time.Millisecond ||
		song.Timeline[3].Time != 12095*time.Millisecond {
		t.Fatalf("unexpected timeline %+v", song.Timeline)
	}
	if strings.Contains(song.Lyrics, "[") || strings.Count(song.Lyrics, "A test line") != 1 {
		t.Fatalf("unexpected plain lyrics %q", song.Lyrics)
	}
}
