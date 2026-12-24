package main

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func (m model) renderHistoryDetail() string {
	entry := *m.HistoryDetail
	rows := []string{ui.ListeningEntryLabel(entry), entry.PlayedAt.Local().Format("2006-01-02 15:04:05")}
	footer := "esc or h to return"
	if entry.Kind == history.KindMedia {
		if position := m.mediaPosition(entry.Media); position > 0 {
			rows = append(rows, "Resume at "+position.Round(time.Second).String())
			footer = "p resume • " + footer
		}
		rows = append(rows, "Source  "+string(entry.Media.Ref.Source.Kind))
		if entry.Media.Ref.Source.Kind == source.KindLocal {
			footer = "L relink file • " + footer
		}
		if entry.Media.Ref.URI != "" {
			rows = append(rows, entry.Media.Ref.URI)
		}
		if entry.Media.Ref.Source.URI != "" && entry.Media.Ref.Source.URI != entry.Media.Ref.URI {
			rows = append(rows, "Provenance  "+entry.Media.Ref.Source.URI)
		}
		if _, err := radio.ParseStreamURL(entry.Media.Ref.URI); entry.Media.Ref.Source.Kind == source.KindLocal || entry.Media.Ref.Source.Kind == source.KindNavidrome || entry.Media.Ref.Source.Kind == source.KindJellyfin || err == nil {
			footer = "r replay media • a queue • " + footer
		}
	} else if station, ok := radio.Find(entry.StationID); ok {
		rows = append(rows, "Station  "+station.Name, "Current endpoint  "+station.StreamURL)
		if station.ImportedFrom != "" {
			rows = append(rows, "Provenance  "+station.ImportedFrom)
		}
		footer = "r tune station • " + footer
	} else {
		rows = append(rows, "Station ID  "+entry.StationID)
	}
	if artist, title := m.historyRelatedTrack(); artist != "" && title != "" {
		footer = "w music search • l related tracks • " + footer
	}
	if artist, title := m.historyRelatedTrack(); entry.Kind == history.KindMedia || (artist != "" && title != "") {
		footer = "f save track • " + footer
	}
	if m.PlaybackStatus != "" {
		rows = append(rows, m.PlaybackStatus)
	}
	if isSpokenWord(entry.Media) {
		return ui.RenderWrappedControls("LISTENING DETAILS", rows, m.Width, "m moments • "+footer)
	}
	return ui.RenderInfoList("LISTENING DETAILS", rows, m.Width, footer)
}

func (m model) playHistoryDetail(resume bool) model {
	entry := *m.HistoryDetail
	var next model
	var loaded bool
	if entry.Kind == history.KindMedia {
		if resume {
			next, loaded = m.resumeMedia(entry.Media)
		} else {
			next, loaded = m.loadSourceMedia(entry.Media)
		}
	} else {
		station, ok := radio.Find(entry.StationID)
		if !ok {
			return m
		}
		next, loaded = m.loadStation(*station)
	}
	if loaded {
		next.ActiveIntent = radio.Intent{}
		next.FailedStationIDs = nil
		next.HistoryDetail = nil
		next.ListeningHistoryOpen = false
	}
	return next
}

func (m model) sessionSummaries() []history.SessionSummary {
	return history.Summarize(m.listeningEntries())
}

func (m model) renderSessionSummaries() string {
	summaries := m.sessionSummaries()
	var rows []string
	if len(summaries) == 0 {
		rows = append(rows, "No recorded sessions yet.")
	} else {
		end := len(summaries) - min(m.SessionSummariesOffset, len(summaries)-1)
		for i := end - 1; i >= max(0, end-m.infoListRows()); i-- {
			session := summaries[i]
			rows = append(rows, fmt.Sprintf("%s  •  %d station visits  •  %d radio tracks  •  %d media plays",
				session.First.Local().Format("2006-01-02 15:04"), session.Stations, session.Tracks, session.Media))
		}
	}
	return ui.RenderInfoList("LISTENING SESSIONS", rows, m.Width, "↑/↓ scroll • u or esc to return")
}
