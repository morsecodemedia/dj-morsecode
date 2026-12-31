package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

var sleepIntervals = []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 90 * time.Minute}

type sleepTimer struct {
	Open       bool
	Index      int
	Deadline   time.Time
	RootID     int64
	ChapterEnd time.Duration
}

func (s sleepTimer) status(now time.Time) string {
	switch {
	case !s.Deadline.IsZero():
		return "Sleep timer · " + max(0, s.Deadline.Sub(now)).Round(time.Second).String() + " left"
	case s.ChapterEnd > 0:
		return "Sleep timer · end of chapter"
	case s.RootID != 0:
		return "Sleep timer · end of episode or book"
	}
	return "Sleep timer off"
}

func (m model) sleepTimerOptions() []string {
	var options []string
	for _, interval := range sleepIntervals {
		options = append(options, fmt.Sprintf("%d minutes", int(interval.Minutes())))
	}
	if isSpokenWord(m.SourceMedia) && m.PlayingEntryID != 0 {
		options = append(options, "End of episode or book")
		if m.nextSleepChapter() > 0 {
			options = append(options, "End of current chapter")
		}
	}
	return options
}

func (m model) nextSleepChapter() time.Duration {
	if m.Chapters.Root != m.PlayingEntryID {
		return 0
	}
	for _, chapter := range m.Chapters.Chapters {
		if chapter.Start > m.LastPlayback.Position {
			return chapter.Start
		}
	}
	if len(m.Chapters.Chapters) > 0 {
		return m.LastPlayback.Duration
	}
	return 0
}

func (m model) updateSleepTimer(key string, now time.Time) model {
	s := &m.SleepTimer
	options := m.sleepTimerOptions()
	s.Index = min(s.Index, len(options)-1)
	switch key {
	case "esc":
		s.Open = false
	case "up", "k":
		s.Index = max(0, s.Index-1)
	case "down", "j":
		s.Index = min(len(options)-1, s.Index+1)
	case "c":
		*s = sleepTimer{}
	case "enter":
		index := s.Index
		*s = sleepTimer{}
		if index < len(sleepIntervals) {
			s.Deadline = now.Add(sleepIntervals[index])
		} else {
			s.RootID = m.PlayingEntryID
			if index > len(sleepIntervals) {
				s.ChapterEnd = m.nextSleepChapter()
			}
		}
		m.PlaybackStatus = s.status(now)
	}
	return m
}

func (m model) renderSleepTimer() string {
	s := m.SleepTimer
	rows := []string{s.status(time.Now())}
	for i, option := range m.sleepTimerOptions() {
		if i == s.Index {
			option = "▶ " + option
		}
		rows = append(rows, option)
	}
	return ui.RenderWrappedControls("SLEEP TIMER", rows, m.Width, "enter set • ↑/↓ select • c cancel timer • esc back")
}

func (m model) checkSleepTimer(snapshot playbackSnapshot, now time.Time) (model, bool) {
	s := m.SleepTimer
	if s.RootID != 0 && s.RootID != m.PlayingEntryID {
		m.SleepTimer = sleepTimer{Open: s.Open}
		return m, false
	}
	wall := !s.Deadline.IsZero() && !now.Before(s.Deadline)
	chapter := s.ChapterEnd > 0 && snapshot.RootID == s.RootID && snapshot.Position >= s.ChapterEnd
	if !wall && !chapter {
		return m, false
	}
	if m.Player != nil {
		if err := m.Player.Stop(); err != nil {
			m.SleepTimer = sleepTimer{Open: s.Open}
			m.PlaybackStatus = safeDiagnostic(err.Error())
			return m, false
		}
	}
	m = m.checkpointMedia(snapshot, now, true).clearLoadedPlayback().cancelDJSetFor("Sleep timer stopped playback.").clearRadioInterlude()
	m.SleepTimer = sleepTimer{Open: s.Open}
	m.LastPlayback = playbackSnapshot{IsIdle: true}
	m.ActiveIntent = radio.Intent{}
	m.FailedStationIDs = nil
	m.PlaybackStatus = "Sleep timer stopped playback."
	return m, true
}
