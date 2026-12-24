package main

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type historyPrivacyView struct {
	Open             bool
	Field, Kind      int
	From, To, Status string
	Plan             observation.HistoryDeletion
}

var deletionKinds = []string{"All listening entries", "Station tunes", "Media", "Radio tracks"}

func (m model) openHistoryPrivacy() model {
	if m.ObservationHistory != nil {
		today := time.Now().Format(time.DateOnly)
		m.HistoryPrivacy = historyPrivacyView{Open: true, From: today, To: today}
	}
	return m
}

func (m model) updateHistoryPrivacy(msg tea.KeyMsg) model {
	if m.HistoryRetention.Open {
		return m.updateHistoryRetention(msg)
	}
	v := &m.HistoryPrivacy
	switch msg.String() {
	case "esc":
		if v.Plan.Count > 0 {
			v.Plan = observation.HistoryDeletion{}
			v.Status = ""
		} else {
			v.Open = false
		}
	case "ctrl+r":
		if v.Plan.Count == 0 {
			return m.openHistoryRetention()
		}
	case "ctrl+p":
		m.ObservationHistory.Paused = !m.ObservationHistory.Paused
		m.resetRadioListening()
		m.ListeningSample = listeningSample{}
	case "tab":
		if v.Plan.Count == 0 {
			v.Field = (v.Field + 1) % 3
		}
	case "enter":
		if v.Plan.Count > 0 {
			break
		}
		from, e1 := time.ParseInLocation(time.DateOnly, v.From, time.Local)
		to, e2 := time.ParseInLocation(time.DateOnly, v.To, time.Local)
		if e1 != nil || e2 != nil || to.Before(from) {
			v.Status = "Enter a valid date range in YYYY-MM-DD format."
			break
		}
		plan, err := m.ObservationHistory.PreviewDeletion(observation.HistoryRange{From: from, Until: to.AddDate(0, 0, 1),
			Stations: v.Kind == 0 || v.Kind == 1, Media: v.Kind == 0 || v.Kind == 2, Tracks: v.Kind == 0 || v.Kind == 3})
		if err != nil {
			v.Status = safeDiagnostic(err.Error())
		} else if plan.Count == 0 {
			v.Status = "No entries match that range."
		} else {
			v.Plan = plan
			v.Status = fmt.Sprintf("Delete %d recorded entries? Press y to confirm.", plan.Count)
		}
	default:
		if v.Plan.Count > 0 {
			if msg.String() == "y" {
				if err := m.ObservationHistory.ApplyDeletion(v.Plan); err != nil {
					v.Status = safeDiagnostic(err.Error())
				} else {
					v.Status = fmt.Sprintf("Deleted %d entries.", v.Plan.Count)
					m.ListeningHistoryOffset = 0
				}
				v.Plan = observation.HistoryDeletion{}
			}
		} else if v.Field == 0 {
			v.From = editLine(v.From, msg)
		} else if v.Field == 1 {
			v.To = editLine(v.To, msg)
		} else {
			switch msg.String() {
			case "left", "h":
				v.Kind = (v.Kind + len(deletionKinds) - 1) % len(deletionKinds)
			case "right", "l":
				v.Kind = (v.Kind + 1) % len(deletionKinds)
			}
		}
	}
	return m
}

func (m model) renderHistoryPrivacy() string {
	if m.HistoryRetention.Open {
		return m.renderHistoryRetention()
	}
	v := m.HistoryPrivacy
	state := "Recording this session"
	if m.ObservationHistory.Paused {
		state = "Recording paused for this session"
	}
	fields := []string{"First day  " + v.From, "Last day  " + v.To, "Type  " + deletionKinds[v.Kind]}
	fields[v.Field] = "▶ " + fields[v.Field]
	rows := append([]string{state}, fields...)
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	footer := "ctrl+p pause/resume • ctrl+r retention • tab field • ←/→ type • enter review • esc back"
	if v.Plan.Count > 0 {
		footer = "y delete reviewed entries • esc cancel"
	}
	return ui.RenderWrappedControls("HISTORY PRIVACY", rows, m.Width, footer)
}
