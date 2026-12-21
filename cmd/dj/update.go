package main

import (
	tea "github.com/charmbracelet/bubbletea"
)

func (m model) updateWindowSize(
	msg tea.WindowSizeMsg,
) (tea.Model, tea.Cmd) {

	m.Width = msg.Width
	m.Height = msg.Height
	if m.ListeningHistoryOpen {
		m.ListeningHistoryOffset = min(m.ListeningHistoryOffset, m.maxListeningHistoryOffset())
	}

	if m.StationHealthOpen {
		m.StationHealthOffset = min(m.StationHealthOffset, m.maxStationHealthOffset())
	}

	return m, nil

}
