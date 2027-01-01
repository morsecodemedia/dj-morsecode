package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/controls"
)

func TestShowCalendarIsVisibleAndSearchable(t *testing.T) {
	setStationImportConfig(t)
	t.Setenv(agendaVideoKeyEnv, "")
	m := (model{Width: 50, Height: 12}).openPalette()
	if !strings.Contains(m.renderPalette(), "Show calendar · i c") {
		t.Fatal("Show calendar is missing from the initial palette viewport")
	}
	for _, query := range []string{"calendar", "show calendar", "followed show calendar", "agenda"} {
		m.Palette.Query = query
		if rows := m.Palette.results(); len(rows) == 0 || rows[0].Action != controls.ActionOpenShowCalendar {
			t.Fatalf("query %q did not prioritize Show calendar: %+v", query, rows)
		}
	}
	next, cmd := m.updatePalette(tea.KeyMsg{Type: tea.KeyEnter})
	if calendar := next.(model).ShowCalendar; !calendar.Open || calendar.Agenda == nil || cmd == nil {
		t.Fatal("palette did not open the unified calendar")
	}
	m = model{CommandMode: controls.ModeInfo}
	next, _ = m.updateKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if !next.(model).ShowCalendar.Open {
		t.Fatal("Info shortcut did not open the calendar")
	}
}

func TestEnhancementsTogglesASCIIVisualizer(t *testing.T) {
	t.Setenv("DJ_MORSECODE_ANIMATIONS_DIR", "")
	m := model{Width: 80, Height: 24}
	key := func(value rune) tea.Cmd {
		t.Helper()
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{value}})
		m = next.(model)
		return cmd
	}
	key('e')
	if !strings.Contains(m.footerText(), "v ASCII visualizer (off)") {
		t.Fatal("Enhancements did not display the visualizer toggle")
	}
	if key('v') == nil || m.ASCIIVisualizer == nil || len(m.ASCIIVisualizer.frame) == 0 {
		t.Fatal("could not start the built-in visualizer")
	}
	previous := m.ASCIIVisualizer.playlist
	key('e')
	if !strings.Contains(m.View(), "v turn ASCII visualizer off") {
		t.Fatal("Enhancements did not display the off control")
	}
	key('v')
	if m.ASCIIVisualizer != nil || m.CommandMode != controls.ModeNone {
		t.Fatal("visualizer did not close")
	}
	key('e')
	key('v')
	if _, cmd := m.Update(asciiVideoTick{playlist: previous}); cmd != nil {
		t.Fatal("visualizer accepted a tick from its previous activation")
	}
}
