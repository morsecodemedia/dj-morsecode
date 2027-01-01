package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const radioParadiseNowPlaying = "https://api.radioparadise.com/api/now_playing?chan=0"

const kexpRecentPlays = "https://api.kexp.org/v2/plays/?limit=6"

type publisherRadioPlay struct {
	Artist, Song, Album string
	RecordingID         string `json:"recording_id"`
	PlayType            string `json:"play_type"`
	LivePerformance     bool   `json:"is_live"`
	Airdate, EndsAt     time.Time
	Publisher           string
	Rejection           string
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
	match := publisherRadioPlay{Rejection: "different recording"}
	for _, candidate := range page.Results {
		identity := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: candidate.Artist, Title: candidate.Song}
		if candidate.PlayType != "trackplay" || !item.SameTrackIdentity(identity) {
			continue
		}
		age := now.Sub(candidate.Airdate)
		if age < -15*time.Second || age > 12*time.Minute {
			if match.Airdate.IsZero() {
				match.Rejection = "stale or future airing"
			}
			continue
		}
		if !match.Airdate.IsZero() && !candidate.Airdate.Equal(match.Airdate) {
			return publisherRadioPlay{Rejection: "repeated airing"}, false
		}
		candidate.Publisher = "KEXP playlist"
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
	if !ok || !m.PlaybackItem.HasTrackIdentity() || m.RadioPublisherCancel != nil || m.RadioLyricsClock.backupMismatch {
		return m, nil
	}
	address, scope, read := radioPublisherAdapter(*station, m.StationEndpoint)
	if read == nil {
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
		client := remote.WithBudget(base, scope)
		result.play, result.ok = read(ctx, client, address, item, time.Now())
		return result
	}
}

type publisherPlayReader func(context.Context, *http.Client, string, metadata.PlaybackItem, time.Time) (publisherRadioPlay, bool)

func radioPublisherAdapter(station radio.Station, endpoint string) (string, string, publisherPlayReader) {

	address, scope, read := kexpRecentPlays, "kexp-playlist", publisherPlayReader(readPublisherRadioPlay)
	if custom := configuredAzuraPublisher(station.ID); custom != "" {
		address, scope, read = custom, "azuracast-radio-lyrics", readAzuraPublisherPlay
	} else if isRadioParadiseMainEndpoint(endpoint) {
		address, scope, read = radioParadiseNowPlaying, "radioparadise-now-playing", readRadioParadisePlay
	} else if soma := somaPlaylistURL(endpoint); soma != "" {
		address, scope, read = soma, "somafm-playlist", readSomaRadioPlay
	} else if fm := twentyFourSevenPlaylistURL(endpoint); fm != "" {
		address, scope, read = fm, "24seven-fm-now-playing", readTwentyFourSevenRadioPlay
	} else if isTheCurrentEndpoint(endpoint) {
		address, scope, read = theCurrentScheduleURL, "the-current-schedule", readTheCurrentRadioPlay
	} else if !isKEXPURL(station.Homepage) {
		return "", "", nil
	}
	return address, scope, read
}

func (m model) receiveRadioPublisherLyrics(result radioPublisherLyricsMsg, now time.Time) (tea.Model, tea.Cmd) {
	next, cmd := m.applyRadioPublisherLyrics(result, now)
	if m.RadioLyricTrace != nil {
		m.RadioLyricTrace.transition(m, next.(model), now)
	}
	return next, cmd
}

func (m model) applyRadioPublisherLyrics(result radioPublisherLyricsMsg, now time.Time) (tea.Model, tea.Cmd) {
	if result.generation != m.RadioTrackGeneration || result.track != m.LastTrack || result.station != m.CurrentStationID {
		return m, nil
	}
	m = m.cancelRadioPublisherLookup()
	if !result.ok || m.RadioLyricsClock.backupMismatch {
		return m, nil
	}
	if result.play.LivePerformance {
		m.RadioLyricsLiveVersion = true
	}
	clock := &m.RadioLyricsClock
	// Publisher airtime is wall time. Opt in to its use by calibrating
	// transport delay, and only anchor against a recent active sample.
	if clock.track == m.LastTrack && clock.playing && clock.calibrated &&
		!clock.sample.IsZero() && !clock.sample.After(now) && now.Sub(clock.sample) <= 2*TickRate {
		airdate := result.play.Airdate
		if airdate.IsZero() && !result.play.EndsAt.IsZero() && m.PlaybackItem.Duration > 0 {
			airdate = result.play.EndsAt.Add(-m.PlaybackItem.Duration)
		}
		elapsed := clock.sample.Sub(airdate)
		if !airdate.IsZero() && elapsed+clock.correction >= 0 && elapsed <= 12*time.Minute &&
			(m.LyricsLookupDuration <= 0 || elapsed+clock.correction < m.LyricsLookupDuration) {
			if clock.anchored && !clock.publisherAnchor {
				clock.publisherCompared = true
				clock.publisherGap = (elapsed - clock.elapsed).Abs()
			}
			if !clock.anchored {
				clock.anchored, clock.publisherAnchor, clock.elapsed = true, true, elapsed
				clock.anchorSource = result.play.Publisher
				clock.lostAnchor = false
			}
		}
	}

	recordingCmd := lookupPublisherRecording(result.play, m.PlaybackItem, m.LastTrack, m.RadioTrackGeneration)

	if m.Song.Album != "" || strings.TrimSpace(result.play.Album) == "" ||
		m.LyricsState == lyricsUser || m.LyricsState == lyricsLocal || m.LyricsState == lyricsRejected ||
		m.LyricsState == lyricsRemote && !m.RadioLyricsProvisional {
		return m, recordingCmd
	}
	m.Song.Album = strings.TrimSpace(result.play.Album)
	next, cmd := m.startLyricsLookup(m.Song.Artist, m.Song.Title, m.LyricsLookupDuration)
	return next, tea.Batch(cmd, recordingCmd)
}

func isRadioParadiseMainEndpoint(address string) bool {
	endpoint, err := url.Parse(address)
	if err != nil || endpoint.User != nil || endpoint.RawQuery != "" {
		return false
	}
	host := strings.ToLower(endpoint.Hostname())
	if host != "stream.radioparadise.com" && host != "stream-dc1.radioparadise.com" {
		return false
	}
	switch endpoint.Path {
	case "/rp_192m.ogg", "/mp3-192", "/aac-320", "/flac":
		return true
	}
	return false
}

func readRadioParadisePlay(ctx context.Context, client *http.Client, address string, item metadata.PlaybackItem, now time.Time) (publisherRadioPlay, bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "dj-morsecode (https://github.com/morsecodemedia/dj-morsecode)")
	response, err := client.Do(request)
	if err != nil {
		return publisherRadioPlay{}, false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return publisherRadioPlay{}, false
	}
	// The feed reports remaining seconds, not track start or track length.
	var payload struct {
		Time                 int
		Artist, Title, Album string
	}
	data, err := remote.ReadLimit(response.Body, 32<<10)
	if err != nil || json.Unmarshal(data, &payload) != nil || payload.Time <= 0 || payload.Time > 12*60 {
		return publisherRadioPlay{}, false
	}
	identity := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: payload.Artist, Title: payload.Title}
	if !item.SameTrackIdentity(identity) {
		return publisherRadioPlay{Rejection: "different recording"}, false
	}
	age, err := time.ParseDuration(response.Header.Get("Age") + "s")
	if err != nil {
		age = 0
	}
	if age < 0 || age > 4*time.Second || time.Duration(payload.Time)*time.Second <= age {
		return publisherRadioPlay{Rejection: "stale or expired airing"}, false
	}
	return publisherRadioPlay{Artist: payload.Artist, Song: payload.Title, Album: payload.Album,
		EndsAt: now.Add(time.Duration(payload.Time)*time.Second - age), Publisher: "Radio Paradise Main Mix"}, true
}
