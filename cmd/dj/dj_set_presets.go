package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type savedDJSet struct {
	Name, VibeID string
	Length       time.Duration
	Stages       [3]int
	Custom       [3]djSetStage `json:",omitzero"`
}

func djSetFolder() (string, error) {
	config, err := os.UserConfigDir()
	return filepath.Join(config, "dj-morsecode", "saved-dj-sets"), err
}

func (s savedDJSet) filename() string {
	return fmt.Sprintf("%x.json", sha256.Sum256([]byte(strings.ToLower(s.Name))))
}

func (s savedDJSet) valid() bool {
	_, found := radio.FindPreset(s.VibeID)
	return found && s.Name != "" && cleanStationName(s.Name) == s.Name && len([]rune(s.Name)) <= 100 &&
		slices.Contains(setDurations, s.Length) && validSetStages(s.Custom) &&
		!slices.ContainsFunc(s.Stages[:], func(level int) bool { return level < 1 || level > 5 })
}

func readSavedDJSets(dir string) ([]savedDJSet, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sets []savedDJSet
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() > 4096 {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var set savedDJSet
		if json.Unmarshal(content, &set) != nil || !set.valid() || set.filename() != entry.Name() {
			continue
		}
		sets = append(sets, set)
	}
	slices.SortFunc(sets, func(a, b savedDJSet) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return sets, nil
}

func (m model) updateDJSetView(key tea.KeyMsg) model {
	s := &m.DJSet
	if s.Naming {
		switch key.String() {
		case "esc":
			s.Naming = false
		case "enter":
			name := cleanStationName(s.Name)
			if name == "" || len([]rune(name)) > 100 {
				m.PlaybackStatus = "Use a name between 1 and 100 characters."
				return m
			}
			preview := *s
			preview.Intent = radio.VibeIntent(radio.Presets[s.Vibe])
			saved := savedDJSet{Name: name, VibeID: preview.Intent.ID, Length: setDurations[s.Duration], Custom: s.Custom}
			for i := range saved.Stages {
				saved.Stages[i] = preview.target(i)
			}
			dir, err := djSetFolder()
			if err == nil {
				err = saveStateJSON(filepath.Join(dir, saved.filename()), saved)
			}
			if err != nil {
				m.PlaybackStatus = err.Error()
				return m
			}
			s.Naming = false
			m.PlaybackStatus = "Saved " + name + "."
		default:
			s.Name = editLine(s.Name, key)
		}
		return m
	}
	if s.Browsing {
		switch key.String() {
		case "esc", "b":
			s.Browsing = false
		case "up", "k":
			s.SavedIndex = max(0, s.SavedIndex-1)
		case "down", "j":
			s.SavedIndex = min(max(0, len(s.Saved)-1), s.SavedIndex+1)
		case "enter":
			if len(s.Saved) > 0 {
				saved := s.Saved[s.SavedIndex]
				s.Vibe = slices.IndexFunc(radio.Presets, func(p radio.Preset) bool { return p.ID == saved.VibeID })
				if s.Vibe < 0 {
					s.Vibe = 0
					return m
				}
				s.Duration, s.Stages, s.Name = slices.Index(setDurations, saved.Length), saved.Stages, saved.Name
				s.Custom = saved.Custom
				s.Browsing = false
				m.PlaybackStatus = "Loaded " + saved.Name + "."
			}
		}
		return m
	}
	switch key.String() {
	case "e":
		return m.openDJStageEditor()
	case "r":
		return m.openSetRecaps()
	case "s":
		s.Naming = true
		m.PlaybackStatus = ""
	case "b":
		dir, err := djSetFolder()
		if err == nil {
			s.Saved, err = readSavedDJSets(dir)
		}
		if err != nil {
			m.PlaybackStatus = err.Error()
			return m
		}
		s.Browsing, s.SavedIndex = true, 0
	case "1", "2", "3":
		stage := int(key.String()[0] - '1')
		preview := *s
		preview.Intent = radio.VibeIntent(radio.Presets[s.Vibe])
		lo, hi := max(1, preview.Intent.Criteria.MinEnergy), preview.Intent.Criteria.MaxEnergy
		if hi == 0 {
			hi = 5
		}
		level := preview.target(stage) + 1
		if level > hi {
			level = lo
		}
		s.Stages[stage] = level
	default:
		return m.updateDJSetKey(key.String())
	}
	return m
}

func (m model) renderSavedDJSets() string {
	s := m.DJSet
	var rows []string
	count := m.infoListRows()
	start := min(max(0, s.SavedIndex-count/2), max(0, len(s.Saved)-count))
	for i, set := range s.Saved[start:min(len(s.Saved), start+count)] {
		label := fmt.Sprintf("%s • %s • %d/%d/%d", set.Name, set.Length, set.Stages[0], set.Stages[1], set.Stages[2])
		if i+start == s.SavedIndex {
			label = "▶ " + label
		}
		rows = append(rows, label)
	}
	if len(rows) == 0 {
		rows = append(rows, "No saved DJ Sets.")
	}
	return ui.RenderWrappedControls("SAVED DJ SETS", rows, m.Width, "enter preview • ↑/↓ move • esc back")
}
