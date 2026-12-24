package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type historyRetentionView struct {
	Open, Review    bool
	Index           int
	Fields          [3]string
	Draft, Baseline observation.HistoryRetention
	Plan            observation.HistoryDeletion
	Status          string
}

func historyRetentionPath() (string, error) {
	path, err := recapFilePath()
	return filepath.Join(filepath.Dir(path), "history-retention.json"), err
}

func applyAutomaticRetention(sink *observation.ListeningSink) error {
	path, err := historyRetentionPath()
	if err != nil {
		return err
	}
	settings, err := readOptionalJSON[observation.HistoryRetention](path)
	if err != nil || settings == (observation.HistoryRetention{}) {
		return err
	}
	plan, err := sink.PreviewRetention(settings, time.Now())
	if err != nil || plan.Count == 0 {
		return err
	}
	return sink.ApplyDeletion(plan)
}

func (m model) openHistoryRetention() model {
	path, err := historyRetentionPath()
	var rule observation.HistoryRetention
	if err == nil {
		rule, err = readOptionalJSON[observation.HistoryRetention](path)
	}
	v := historyRetentionView{Open: true, Baseline: rule, Fields: [3]string{strconv.Itoa(rule.Stations), strconv.Itoa(rule.Media), strconv.Itoa(rule.Tracks)}}
	if err != nil {
		v.Status = err.Error()
	}
	m.HistoryRetention = v
	return m
}

func (m model) updateHistoryRetention(key tea.KeyMsg) model {
	v := &m.HistoryRetention
	switch key.String() {
	case "esc":
		if v.Review {
			v.Review, v.Status = false, ""
		} else {
			v.Open = false
		}
	case "tab":
		if !v.Review {
			v.Index = (v.Index + 1) % 3
		}
	case "enter":
		if v.Review {
			return m
		}
		var values [3]int
		for i, text := range v.Fields {
			n, err := strconv.Atoi(strings.TrimSpace(text))
			if err != nil || n < 0 || n > 36500 {
				v.Status = "Enter 0 to keep indefinitely or a number of days up to 36500."
				return m
			}
			values[i] = n
		}
		v.Draft = observation.HistoryRetention{Stations: values[0], Media: values[1], Tracks: values[2]}
		plan, err := m.ObservationHistory.PreviewRetention(v.Draft, time.Now())
		if err != nil {
			v.Status = err.Error()
			return m
		}
		v.Plan, v.Review = plan, true
		v.Status = fmt.Sprintf("%d entries expire now. Press y to apply and save for future launches.", plan.Count)
	default:
		if !v.Review {
			v.Fields[v.Index] = editLine(v.Fields[v.Index], key)
			return m
		}
		if key.String() != "y" {
			return m
		}
		path, err := historyRetentionPath()
		if err == nil {
			err = withStateLock(path, func() error {
				current, err := readOptionalJSON[observation.HistoryRetention](path)
				if err != nil {
					return err
				}
				if current != v.Baseline {
					return fmt.Errorf("retention changed in another instance; reopen the editor")
				}
				if v.Plan.Count > 0 {
					if err := m.ObservationHistory.ApplyDeletion(v.Plan); err != nil {
						return err
					}
				}
				return saveStateJSON(path, v.Draft)
			})
		}
		if err != nil {
			v.Status = err.Error()
			v.Review = false
			return m
		}
		v.Open = false
		m.HistoryPrivacy.Status = "History retention saved."
	}
	return m
}

func (m model) renderHistoryRetention() string {
	v := m.HistoryRetention
	footer := "tab type • enter review • esc back"
	if v.Review {
		footer = "y confirm • esc edit"
	}
	rows := []string{"Keep station tunes  " + v.Fields[0], "Keep media  " + v.Fields[1], "Keep radio tracks  " + v.Fields[2], "Days to retain · 0 keeps indefinitely"}
	rows[v.Index] = "▶ " + rows[v.Index]
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("HISTORY RETENTION", rows, m.Width, footer)
}
