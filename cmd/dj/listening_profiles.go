package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type listeningProfile struct {
	Name    string
	Home    homeLayout
	Variety stationVariety
	Level   audioLeveling
	Speed   float64
}

type listeningProfilesView struct {
	Undo          *listeningProfile
	UndoUntil     time.Time
	Open, Naming  bool
	Index         int
	Items         []listeningProfile
	Input, Status string
}

func listeningProfilesPath() (string, error) {
	root, err := os.UserConfigDir()
	return filepath.Join(root, "dj-morsecode", "listening-profiles.json"), err
}

func (m model) openListeningProfiles() model {
	path, err := listeningProfilesPath()
	m.ListeningProfiles = listeningProfilesView{Open: true}
	if err == nil {
		var data []byte
		data, err = os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(data, &m.ListeningProfiles.Items)
		}
	}
	if err != nil && !os.IsNotExist(err) {
		m.ListeningProfiles.Status = err.Error()
	}
	return m
}

func (m model) updateListeningProfiles(key tea.KeyMsg) model {
	v := &m.ListeningProfiles
	if v.Naming {
		switch key.String() {
		case "esc":
			v.Naming = false
		case "enter":
			name := strings.TrimSpace(v.Input)
			if !validQueueName(name) {
				v.Status = "Choose a profile name."
				return m
			}
			path, err := listeningProfilesPath()
			var items []listeningProfile
			if err == nil {
				err = withStateLock(path, func() error {
					current, err := readOptionalJSON[[]listeningProfile](path)
					if err != nil {
						return err
					}
					if slices.ContainsFunc(current, func(item listeningProfile) bool { return strings.EqualFold(item.Name, name) }) {
						return fmt.Errorf("choose a new profile name")
					}
					item := m.currentProfileSettings()
					item.Name = name
					items = append(current, item)
					return saveStateJSON(path, items)
				})
			}
			if err != nil {
				v.Status = err.Error()
				return m
			}
			v.Items, v.Index, v.Naming, v.Status = items, len(items)-1, false, "Profile saved. Press u to undo."
			v.Undo, v.UndoUntil = &items[len(items)-1], time.Now().Add(undoWindow)
		default:
			v.Input = editLine(v.Input, key)
		}
		return m
	}
	switch key.String() {
	case "esc":
		v.Open = false
	case "u":
		return m.undoListeningProfile()
	case "a":
		v.Naming, v.Input = true, ""
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(max(0, len(v.Items)-1), v.Index+1)
	case "enter":
		if len(v.Items) == 0 {
			return m
		}
		return m.applyListeningProfile(v.Items[v.Index])
	}
	return m
}

func (m model) applyListeningProfile(item listeningProfile) model {
	if item.Variety.Bias < 0 || item.Variety.Bias >= len(varietyBiases) || item.Variety.Recent < 0 || item.Variety.Recent > 20 ||
		!slices.Contains(spokenSpeeds, item.Speed) || slices.ContainsFunc(item.Level[:], func(x int) bool { return x < 0 || x >= len(audioLevelStrengths) }) {
		m.ListeningProfiles.Status = "Profile contains invalid playback settings."
		return m
	}
	if m.ProfileBaseline == nil {
		baseline := m.currentProfileSettings()
		m.ProfileBaseline = &baseline
	}
	m.HomeLayout, m.StationVariety, m.AudioLeveling, m.SpokenSpeed = item.Home, item.Variety, item.Level, item.Speed
	m.HomeIndex = 0
	m = m.applyMediaSpeed(m.SourceMedia).applyAudioLeveling(m.SourceMedia, m.CurrentStationID != "")
	m.PlaybackStatus = "Using " + item.Name + " for this launch."
	m.ListeningProfiles.Open = false
	return m
}

func (m model) renderListeningProfiles() string {
	v := m.ListeningProfiles
	footer := "a save current settings • enter apply • ↑/↓ select • esc back"
	var rows []string
	if v.Naming {
		rows = []string{"Profile name  " + v.Input + "▏"}
		footer = "enter save • esc cancel"
	} else {
		count := m.visibleListRows(footer, 1)
		start := min(max(0, v.Index-count/2), max(0, len(v.Items)-count))
		for i, item := range v.Items[start:min(start+count, len(v.Items))] {
			text := fmt.Sprintf("%s · spoken speed %g×", item.Name, item.Speed)
			if i+start == v.Index {
				text = "▶ " + text
			}
			rows = append(rows, text)
		}
		if len(rows) == 0 {
			rows = append(rows, "No saved listening profiles.")
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("LISTENING PROFILES", rows, m.Width, footer)
}

func (m model) currentProfileSettings() listeningProfile {
	return listeningProfile{Home: m.HomeLayout, Variety: m.StationVariety, Level: m.AudioLeveling, Speed: m.spokenSpeed()}
}

func (m model) persistedProfile() listeningProfile {
	if m.ProfileBaseline != nil {
		return *m.ProfileBaseline
	}
	return m.currentProfileSettings()
}

func (m *model) setProfileBaseline(settings listeningProfile) {
	if m.ProfileBaseline != nil {
		m.ProfileBaseline = &settings
	}
}
