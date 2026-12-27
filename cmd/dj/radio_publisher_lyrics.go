package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const kexpRecentPlays = "https://api.kexp.org/v2/plays/?limit=6"

type publisherRadioPlay struct {
	Artist, Song, Album string
	PlayType            string `json:"play_type"`
	LivePerformance     bool   `json:"is_live"`
	Airdate             time.Time
}

type radioPublisherLyricsMsg struct {
	generation     uint64
	track, station string
	play           publisherRadioPlay
	ok             bool
}

func readPublisherRadioPlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "dj-morsecode (https://github.com/morsecodemedia/dj-morsecode)")
	response, err := client.Do(req)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return publisherRadioPlay{}, false
	}
	data, err := remote.ReadLimit(response.Body, 256<<10)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	var page struct{ Results []publisherRadioPlay }
	if json.Unmarshal(data, &page) != nil {
		return publisherRadioPlay{}, false
	}
	var match publisherRadioPlay
	for _, candidate := range page.Results {
		age := now.Sub(candidate.Airdate)
		identity := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: candidate.Artist, Title: candidate.Song}
		if candidate.PlayType != "trackplay" || age < -15*time.Second || age > 12*time.Minute || !item.SameTrackIdentity(identity) {
			continue
		}
		if !match.Airdate.IsZero() && !candidate.Airdate.Equal(match.Airdate) {
			return publisherRadioPlay{}, false
		}
		match = candidate
	}
	return match, !match.Airdate.IsZero()
}

func (m model) cancelRadioPublisherLookup() model {
	if m.RadioPublisherCancel != nil {
		m.RadioPublisherCancel()
		m.RadioPublisherCancel = nil
	}
	return m
}

func (m model) lookupRadioPublisherLyrics() (model, tea.Cmd) {
	station, ok := m.CurrentStation()
	if !ok || !isKEXPURL(station.Homepage) || !m.PlaybackItem.HasTrackIdentity() {
		return m, nil
	}
	result := radioPublisherLyricsMsg{generation: m.RadioTrackGeneration, track: m.LastTrack, station: station.ID}
	item := m.PlaybackItem
	parent, cancel := context.WithCancel(context.Background())
	m.RadioPublisherCancel = cancel
	return m, func() tea.Msg {
		ctx, stop := context.WithTimeout(parent, 4*time.Second)
		defer stop()
		base := remote.Client(4*time.Second, "")
		defer base.CloseIdleConnections()
		client := remote.WithBudget(base, "kexp-playlist")
		result.play, result.ok = readPublisherRadioPlay(ctx, client, kexpRecentPlays, item, time.Now())
		return result
	}
}

func (m model) receiveRadioPublisherLyrics(result radioPublisherLyricsMsg, now time.Time) (tea.Model, tea.Cmd) {
	if result.generation != m.RadioTrackGeneration || result.track != m.LastTrack || result.station != m.CurrentStationID {
		return m, nil
	}
	m = m.cancelRadioPublisherLookup()
	if !result.ok {
		return m, nil
	}
	if result.play.LivePerformance {
		m.RadioLyricsLiveVersion = true
	}
	clock := &m.RadioLyricsClock
	// Publisher airtime is wall time. Opt in to its use by calibrating
	// transport delay, and only anchor against a recent active sample.
	if !clock.anchored && clock.track == m.LastTrack && clock.playing && clock.calibrated &&
		!clock.sample.IsZero() && now.Sub(clock.sample) <= 2*TickRate {
		elapsed := clock.sample.Sub(result.play.Airdate)
		if elapsed+clock.correction >= 0 && elapsed <= 12*time.Minute &&
			(m.LyricsLookupDuration <= 0 || elapsed+clock.correction < m.LyricsLookupDuration) {
			clock.anchored, clock.publisherAnchor, clock.elapsed = true, true, elapsed
		}
	}
	if m.Song.Album != "" || strings.TrimSpace(result.play.Album) == "" ||
		m.LyricsState == lyricsUser || m.LyricsState == lyricsLocal || m.LyricsState == lyricsRejected ||
		m.LyricsState == lyricsRemote && !m.RadioLyricsProvisional {
		return m, nil
	}
	m.Song.Album = strings.TrimSpace(result.play.Album)
	next, cmd := m.startLyricsLookup(m.Song.Artist, m.Song.Title, m.LyricsLookupDuration)
	return next, cmd
}
