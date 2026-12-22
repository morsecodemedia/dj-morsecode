package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
)

func TestMusicLinkCanonicalURLs(t *testing.T) {
	const spotify = "6rqhFgbbKwnb9MLmUQDhG6"
	tests := []struct{ raw, url, kind string }{
		{"https://open.spotify.com/intl-de/track/" + spotify + "?si=discard", "https://open.spotify.com/track/" + spotify, "track"},
		{"https://open.spotify.com/album/" + spotify + "/", "https://open.spotify.com/album/" + spotify, "album"},
		{"https://open.spotify.com/playlist/" + spotify + "#discard", "https://open.spotify.com/playlist/" + spotify, "playlist"},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ&si=discard&list=PLextra", "https://music.youtube.com/watch?v=dQw4w9WgXcQ", "track"},
		{"https://music.youtube.com/playlist?si=discard&list=PLexample-1", "https://music.youtube.com/playlist?list=PLexample-1", "playlist"},
		{"https://music.youtube.com/playlist?list=OLAK5uy_example", "https://music.youtube.com/playlist?list=OLAK5uy_example", "album"},
		{"https://music.youtube.com/browse/MPREb_example?si=discard", "https://music.youtube.com/browse/MPREb_example", "album"},
	}
	for _, test := range tests {
		link, err := parseMusicLink(test.raw)
		if err != nil || link.URL != test.url || link.kind != test.kind {
			t.Errorf("parse %q = %+v, %v", test.raw, link, err)
		}
	}
	for _, input := range []string{
		"http://open.spotify.com/track/" + spotify,
		"https://open.spotify.com.evil.test/track/" + spotify,
		"https://open.spotify.com:99/track/" + spotify,
		"https://user:pass@open.spotify.com/track/" + spotify,
		"https://open.spotify.com/artist/" + spotify,
		"https://spotify.link/abcxyz",
		"https://music.youtube.com/search?v=dQw4w9WgXcQ",
		"https://music.youtube.com/watch?v=dQw4w9WgXcQ&v=00000000000",
		"https://music.youtube.com/playlist?list=../../folder",
	} {
		if link, err := parseMusicLink(input); err == nil {
			t.Errorf("accepted %q as %+v", input, link)
		}
	}
}

func TestMusicLinkBookmarksPersistAndOpenInBrowser(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("PATH", root)
	logPath := filepath.Join(root, "opened")
	t.Setenv("TEST_MUSIC_LINK_OPENED", logPath)
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	if err := os.WriteFile(filepath.Join(root, opener), []byte("#!/bin/sh\nprintf '%s\n' \"$@\" > \"$TEST_MUSIC_LINK_OPENED\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	key := func(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }
	enter := tea.KeyMsg{Type: tea.KeyEnter}

	m := model{Width: 120, Height: 40}
	var hasHomeItem bool
	for _, item := range m.availableHomeItems() {
		hasHomeItem = hasHomeItem || item.Action == controls.ActionOpenMusicLinks
	}
	if !hasHomeItem {
		t.Fatal("Home is missing Music links")
	}
	m = m.openMusicLinks()
	save := func(address, label string) {
		for _, msg := range []tea.KeyMsg{key("a"), key(address), enter, key(label), enter} {
			next, cmd := m.Update(msg)
			if cmd != nil {
				t.Fatal("saving a link launched a command")
			}
			m = next.(model)
		}
	}
	const spotify = "https://open.spotify.com/track/6rqhFgbbKwnb9MLmUQDhG6"
	const youtube = "https://music.youtube.com/playlist?list=OLAK5uy_example"
	save(spotify+"?si=discard", "A track")
	save(youtube, "B album")
	save(spotify, "A track")
	if len(m.MusicLinks.Links) != 2 {
		t.Fatalf("saved links: %+v %s", m.MusicLinks.Links, m.MusicLinks.Status)
	}
	restarted := (model{Width: 120, Height: 40}).openMusicLinks()
	if !strings.Contains(restarted.View(), "A track") || !strings.Contains(restarted.View(), "B album") {
		t.Fatalf("links are missing after restart: %s", restarted.View())
	}
	next, cmd := restarted.Update(enter)
	if cmd == nil {
		t.Fatal("no browser launch command")
	}
	if result := cmd().(musicLinkOpenedMsg); result.err != nil {
		t.Fatal(result.err)
	}
	opened, err := os.ReadFile(logPath)
	if err != nil || string(opened) != spotify+"\n" {
		t.Fatalf("browser got %q, %v", opened, err)
	}
	current := next.(model)
	if current.PendingMedia.Valid() || current.SourceMedia.Valid() || len(current.listeningEntries()) != 0 {
		t.Fatal("browser handoff changed playback or listening state")
	}
	_, _ = current.Update(key("d"))
	remaining := (model{}).openMusicLinks().MusicLinks.Links
	if len(remaining) != 1 || remaining[0].URL != youtube {
		t.Fatalf("removal did not persist: %+v", remaining)
	}
}
