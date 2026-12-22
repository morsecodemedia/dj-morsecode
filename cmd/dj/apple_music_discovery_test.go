package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestAppleMusicDiscoveryHandsOffWithoutQueueing(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("browser handoff uses macOS or Linux opener")
	}
	dir := t.TempDir()
	open := "xdg-open"
	if runtime.GOOS == "darwin" {
		open = "open"
	}
	out := filepath.Join(dir, "opened")
	t.Setenv("PATH", dir)
	t.Setenv("DJ_TEST_OPENED_URL", out)
	if err := os.WriteFile(filepath.Join(dir, open), []byte("#!/bin/sh\nprintf '%s' \"$1\" > \"$DJ_TEST_OPENED_URL\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	address := "https://music.apple.com/us/album/example/123?i=456"
	m := model{Discovery: discoveryView{Open: true, Request: 10, Rows: []discoveryRow{
		{Label: "Example song", Group: "Apple Music", AppleMusicURL: address},
	}}}
	if !strings.Contains(m.renderDiscovery(), "open in browser") {
		t.Fatal("Apple Music result does not explain browser handoff")
	}
	unchanged, cmd := m.updateDiscoveryKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd != nil || len(unchanged.(model).MediaQueue) != 0 {
		t.Fatal("Apple Music link went to the media queue")
	}
	next, cmd := m.updateDiscoveryKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || next.(model).PendingMedia.Valid() {
		t.Fatal("Apple Music link did not stay separate from local playback")
	}
	result := cmd().(appleMusicOpenedMsg)
	if result.Err != nil || result.Request != m.Discovery.Request {
		t.Fatalf("browser result = %+v", result)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != address {
		t.Fatalf("browser opened %q, error %v", got, err)
	}
}
