package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBroadcastRehearsalRendersApprovedAudioAndSilentLiveSlot(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is unavailable")
	}
	dir := t.TempDir()
	audio := filepath.Join(dir, "fixture.wav")
	if err := os.WriteFile(audio, smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	rundown := filepath.Join(dir, "rundown.json")
	if err := os.WriteFile(rundown, []byte(`{"Name":"Fixture","SlotSeconds":3,"Segments":[{"Kind":"audio","Title":"Fixture","File":"fixture.wav","Seconds":1,"ApprovedForBroadcast":true},{"Kind":"live","Title":"Live slot","Seconds":1}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	result := filepath.Join(dir, "rehearsal.wav")
	var out bytes.Buffer
	if err := rehearseBroadcast(t.Context(), rundown, result, &out); err != nil {
		t.Fatalf("%v\n%s", err, &out)
	}
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	const oneSecond = rehearsalSampleRate * rehearsalFrameSize
	if len(data) != 44+3*oneSecond || binary.LittleEndian.Uint32(data[40:44]) != 3*oneSecond {
		t.Fatalf("unexpected output length: %d", len(data))
	}
	if !bytes.Equal(data[44+oneSecond:], make([]byte, 2*oneSecond)) {
		t.Fatal("live placeholder or unfilled slot contains sound")
	}
	if err := rehearseBroadcast(t.Context(), rundown, result, &out); err == nil {
		t.Fatal("second render replaced an existing output")
	}
}
