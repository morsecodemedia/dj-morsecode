package main

import "github.com/morsecodemedia/dj-morsecode/internal/radio"

type radioInterlude struct {
	StationID string
	Intent    radio.Intent
	Ready     bool
}

func (m model) finishRadioInterlude() model {
	if m.RadioInterlude.StationID != "" {
		m.RadioInterlude.Ready = true
		if m.PlaybackStatus == "" {
			m.PlaybackStatus = "Queue finished. Resume radio from Home."
		}
	}
	return m
}

func (m model) resumeRadioInterlude() model {
	interlude := m.RadioInterlude
	if !interlude.Ready {
		return m
	}
	m = m.leaveCommandMode()
	if interlude.Intent.Active() {
		return m.startIntent(interlude.Intent, interlude.StationID)
	}
	station, ok := radio.Find(interlude.StationID)
	if !ok {
		m.PlaybackStatus = "The previous station is unavailable."
		m.RadioInterlude = radioInterlude{}
		return m
	}
	next, _ := m.loadStation(*station)
	return next
}

func (m model) clearRadioInterlude() model {
	m.RadioInterlude = radioInterlude{}
	return m
}
