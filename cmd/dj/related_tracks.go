package main

import (
	"context"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/morsecodemedia/dj-morsecode/internal/history"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type relatedTracksView struct {
	Open      bool
	Loading   bool
	RequestID uint64
	Seed      string
	Items     []source.DiscoveryResult
	Err       error
	Offset    int
}

type relatedTracksMsg struct {
	RequestID uint64
	Items     []source.DiscoveryResult
	Err       error
}

func (m model) historyRelatedTrack() (string, string) {
	if m.HistoryDetail == nil {
		return "", ""
	}
	switch m.HistoryDetail.Kind {
	case history.KindTrack:
		return m.HistoryDetail.Artist, m.HistoryDetail.Title
	case history.KindMedia:
		return m.HistoryDetail.Media.Artist, m.HistoryDetail.Media.Title
	default:
		return "", ""
	}
}

func (m model) openRelatedTracks(artist, title string) (tea.Model, tea.Cmd) {
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	if artist == "" || title == "" {
		m.PlaybackStatus = "Related tracks need a known artist and title."
		return m, nil
	}
	requestID := m.RelatedTracks.RequestID + 1
	m.RelatedTracks = relatedTracksView{Open: true, RequestID: requestID, Seed: artist + " – " + title}
	if m.Discoverer == nil {
		return m, nil
	}
	m.RelatedTracks.Loading = true
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		items, err := m.Discoverer.Discover(ctx, source.DiscoveryRequest{
			Kind: source.DiscoverySimilarTrack, Artist: artist, Title: title, Limit: 10,
		})
		return relatedTracksMsg{RequestID: requestID, Items: items, Err: err}
	}
}

func (m model) relatedTrackRows() []string {
	switch {
	case m.Discoverer == nil:
		return []string{"Set LASTFM_API_KEY to enable Last.fm recommendations."}
	case m.RelatedTracks.Loading:
		return []string{"Looking up similar tracks on Last.fm…"}
	case m.RelatedTracks.Err != nil:
		return []string{"Last.fm lookup failed. Close this view and retry."}
	case len(m.RelatedTracks.Items) == 0:
		return []string{"Last.fm found no related tracks."}
	}
	width := m.Width
	if width <= 0 {
		width = 72
	}
	rows := []string{"Similar to " + m.RelatedTracks.Seed}
	for _, result := range m.RelatedTracks.Items {
		rows = append(rows, result.Item.Artist+" – "+result.Item.Title)
		address := result.Item.Ref.URI
		if _, err := radio.ParseStreamURL(address); err == nil && !strings.ContainsFunc(address, unicode.IsControl) {
			rows = append(rows, strings.Split(ansi.Hardwrap(address, width, true), "\n")...)
		}
	}
	return rows
}

func (m model) updateRelatedTracks(key string) model {
	switch key {
	case "esc":
		m.RelatedTracks.Open = false
	case "up", "k":
		m.RelatedTracks.Offset = max(0, m.RelatedTracks.Offset-1)
	case "down", "j":
		m.RelatedTracks.Offset = min(m.RelatedTracks.Offset+1, max(0, len(m.relatedTrackRows())-m.infoListRows()))
	}
	return m
}

func (m model) renderRelatedTracks() string {
	rows := m.relatedTrackRows()
	count := m.infoListRows()
	offset := min(m.RelatedTracks.Offset, max(0, len(rows)-count))
	return ui.RenderInfoList("RELATED TRACKS FROM LAST.FM", rows[offset:min(len(rows), offset+count)], m.Width, "↑/↓ scroll • esc back")
}
