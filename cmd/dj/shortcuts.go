package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
)

type shortcutBinding struct {
	Key     string
	Command string
}

var configurableCommands = map[string]controls.Action{
	"history":              controls.ActionOpenHistory,
	"stations":             controls.ActionOpenStations,
	"favorites":            controls.ActionOpenFavoriteStations,
	"queue":                controls.ActionOpenMediaQueue,
	"local music":          controls.ActionOpenLocalMusic,
	"podcasts":             controls.ActionOpenPodcasts,
	"saved tracks":         controls.ActionOpenSavedTracks,
	"station health":       controls.ActionOpenStationHealth,
	"provider diagnostics": controls.ActionProviderDiagnostics,
	"search":               controls.ActionSearchSources,
}

var paletteAliases = map[string]string{
	"Listening history":    "played listens recent log",
	"Media queue":          "play next upcoming playlist",
	"Listening profiles":   "preset preferences settings",
	"Radio show guide":     "calendar epg lineup schedule",
	"Show calendar":        "unified agenda broadcast followed shows schedule play schedule",
	"Followed radio shows": "subscriptions calendar on air",
	"Provider diagnostics": "connection doctor troubleshooting",
	"Station health":       "stream failure repair reliability",
	"Local music":          "folder files library",
	"DJ Notes":             "stories facts recording liner notes",
	"Customize Home":       "layout pin rearrange hide",
}

func readShortcuts() (map[string]controls.Action, error) {
	path, err := appConfigPath("shortcuts.json")
	if err != nil {
		return nil, err
	}
	bindings, err := readOptionalJSON[[]shortcutBinding](path)
	if err != nil {
		return nil, err
	}
	result := make(map[string]controls.Action)
	for _, binding := range bindings {
		key, command := strings.ToLower(strings.TrimSpace(binding.Key)), strings.ToLower(strings.TrimSpace(binding.Command))
		// Function keys keep custom bindings separate from normal typing and
		// from the terminal's own Ctrl-key controls.
		if !slices.Contains([]string{"f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12"}, key) {
			return nil, fmt.Errorf("shortcut %q is reserved; choose F2 through F12", key)
		}
		if _, exists := result[key]; exists {
			return nil, fmt.Errorf("shortcut %q is assigned more than once", key)
		}
		action, ok := configurableCommands[command]
		if !ok {
			return nil, fmt.Errorf("unknown shortcut command %q; use %s", command, strings.Join(slices.Sorted(maps.Keys(configurableCommands)), ", "))
		}
		result[key] = action
	}
	return result, nil
}
