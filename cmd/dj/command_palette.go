package main

import (
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type paletteCommand struct {
	Label, Shortcut string
	Action          controls.Action
	Intent          radio.Intent
}

type commandPalette struct {
	Open     bool
	Query    string
	Index    int
	Commands []paletteCommand
}

func (m model) paletteCommands() []paletteCommand {
	commands := []paletteCommand{
		{Label: "Listening reports"},
		{Label: "Listening history", Shortcut: "i h", Action: controls.ActionOpenHistory},
		{Label: "Catalog maintenance"},
		{Label: "Station health", Shortcut: "i s", Action: controls.ActionOpenStationHealth},
		{Label: "Provider diagnostics", Shortcut: "i d", Action: controls.ActionProviderDiagnostics},
		{Label: "Sleep timer", Shortcut: "ctrl+t"},
		{Label: "Keyboard help", Shortcut: "?"},
		{Label: "Customize Home", Shortcut: "H"},
		{Label: "Audio leveling"},
		{Label: "ASCII visualizer"},
		{Label: "Radio show guide"},
		{Label: "Followed radio shows"},
		{Label: "Followed show calendar"},
		{Label: "DJ schedule"},
		{Label: "Programming rules"},
		{Label: "Rotation preview"},
		{Label: "Smart queues"},
		{Label: "Offline transcript search"},
		{Label: "Audiobook shelf"},
		{Label: "Batch file relink"},
		{Label: "Discovery variety"},
		{Label: "Listening profiles"},
	}
	for _, item := range m.homeActions() {
		shortcut := ""
		switch item.Action {
		case controls.ActionSearchSources:
			shortcut = "/"
		case controls.ActionOpenStations:
			shortcut = "t s"
		case controls.ActionOpenFavoriteStations:
			shortcut = "t f"
		case controls.ActionOpenYouTube:
			shortcut = "t y"
		case controls.ActionOpenPodcasts:
			shortcut = "t p"
		}
		commands = append(commands, paletteCommand{Label: item.Label, Shortcut: shortcut, Action: item.Action, Intent: item.Intent})
	}
	if m.Player != nil && !m.homeActive() {
		commands = append(commands,
			paletteCommand{Label: "Pause or resume playback", Shortcut: "c p", Action: controls.ActionTogglePause},
			paletteCommand{Label: "Mute or unmute", Shortcut: "c m", Action: controls.ActionToggleMute},
			paletteCommand{Label: "Stop playback", Shortcut: "c s", Action: controls.ActionStopPlayback},
			paletteCommand{Label: "Playback inspector", Shortcut: "i p", Action: controls.ActionPlaybackInspector})
	}
	for i := range commands {
		for _, key := range slices.Sorted(maps.Keys(m.CustomShortcuts)) {
			if m.CustomShortcuts[key] == commands[i].Action {
				commands[i].Shortcut = strings.Trim(commands[i].Shortcut+" "+key, " ")
			}
		}
	}
	return commands
}

func (v commandPalette) results() []paletteCommand {
	return slices.DeleteFunc(slices.Clone(v.Commands), func(c paletteCommand) bool {
		return !matchesDiscovery(v.Query, c.Label, c.Shortcut, paletteAliases[c.Label])
	})
}

func (m model) openPalette() model {
	m.Palette = commandPalette{Open: true, Commands: m.paletteCommands()}
	return m
}

func (m model) updatePalette(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.Palette
	switch msg.String() {
	case "esc", "ctrl+k":
		v.Open = false
	case "up":
		v.Index = max(0, v.Index-1)
	case "down":
		v.Index = min(v.Index+1, max(0, len(v.results())-1))
	case "enter":
		rows := v.results()
		if len(rows) == 0 {
			return m, nil
		}
		command := rows[v.Index]
		v.Open = false
		m = m.leaveCommandMode()
		if command.Shortcut == "ctrl+t" {
			m.SleepTimer.Open = true
			return m, nil
		}
		if command.Label == "Listening reports" {
			m.ListeningReport = listeningReportView{Open: true}
			return m, nil
		}
		if command.Label == "Listening profiles" {
			return m.openListeningProfiles(), nil
		}
		if command.Label == "Discovery variety" {
			m.VarietyOpen = true
			return m, nil
		}
		if command.Label == "Batch file relink" {
			return m.openBatchRelink()
		}
		if command.Label == "Audiobook shelf" {
			return m.openAudiobookShelf()
		}
		if command.Label == "Offline transcript search" {
			m.TranscriptLibrary.Open, m.TranscriptLibrary.Editing = true, true
			return m, nil
		}
		if command.Label == "Smart queues" {
			return m.openSmartQueues(), nil
		}
		if command.Label == "Programming rules" {
			m.ProgrammingControls.Open = true
			return m, nil
		}
		if command.Label == "Rotation preview" {
			m.RotationPreview = true
			return m, nil
		}
		if command.Label == "Catalog maintenance" {
			return m.openCatalogMaintenance(), nil
		}
		if command.Label == "DJ schedule" {
			return m.openDJSchedule(), nil
		}
		if command.Label == "Followed show calendar" {
			return m.openShowCalendar()
		}
		if command.Label == "Followed radio shows" {
			return m.openFollowedRadioShows()
		}
		if command.Label == "Radio show guide" {
			return m.openRadioShowGuide()
		}
		if command.Label == "ASCII visualizer" {
			return m.openASCIIVisualizer()
		}
		if command.Label == "Audio leveling" {
			m.AudioLevelOpen = true
			return m, nil
		}
		if command.Shortcut == "H" {
			return m.openHomeLayout(), nil
		}
		if command.Shortcut == "?" {
			m.HelpOpen = true
			m.HelpOffset = 0
			return m, nil
		}
		if command.Action == controls.ActionSuggestedIntent && command.Intent.Active() {
			return m.startIntent(command.Intent, ""), nil
		}
		return m.applyControlAction(command.Action)
	default:
		v.Query = editLine(v.Query, msg)
		v.Index = 0
	}
	return m, nil
}

func (m model) renderPalette() string {
	const footer = "type to filter • ↑/↓ select • enter run • esc back"
	v := m.Palette
	items := v.results()
	count := m.visibleListRows(footer, 1)
	rows := []string{"Command  " + v.Query + "▏"}
	if len(items) == 0 {
		rows = append(rows, "No matching commands.")
	}
	start := min(max(0, v.Index-count/2), max(0, len(items)-count))
	for i, command := range items[start:min(start+count, len(items))] {
		line := command.Label
		if command.Shortcut != "" {
			line += " · " + command.Shortcut
		}
		if start+i == v.Index {
			line = "▶ " + line
		}
		rows = append(rows, line)
	}
	return ui.RenderWrappedControls("COMMAND PALETTE", rows, m.Width, footer)
}
